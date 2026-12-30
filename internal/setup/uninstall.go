package setup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/d-daemon/hexrex/internal/preview"
	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/store"
	"github.com/d-daemon/hexrex/internal/theme"
)

func Uninstall(ctx context.Context, env Env, cli RexCLI, c rex.Client, o Options) error {
	cfg, err := FindConfig(env)
	if err != nil {
		return err
	}
	found, err := findLoaded(ctx, cfg, cli)
	if err != nil {
		return err
	}
	if found.Block == nil {
		switch {
		case found.Rexpkg > 0:
			env.say("rexpkg installed HexRex, so rexpkg has to remove it: rexpkg remove hexrex")
			env.say("Nothing was changed.")
			return nil
		case found.Line > 0:
			env.say("Line %d of %s loads HexRex, but HexRex didn't add it. Remove it by hand.", found.Line, env.short(cfg.Path))
			env.say("Nothing was changed.")
			return nil
		case found.Server:
			env.say("Rex has HexRex loaded, but %s doesn't mention it. If you just removed it, run: rex config reload", env.short(cfg.Path))
		default:
			env.say("HexRex isn't in your Rex config.")
		}
		if !o.Purge {
			return nil
		}
	}
	dirs, err := StateDirs(env)
	if err != nil {
		return err
	}
	dir := dirs[0]

	backup := ""
	if b := found.Block; b != nil {
		if cli == nil {
			return fmt.Errorf("%w, and HexRex needs it to check the change. You can remove lines %d to %d of %s by hand",
				rex.ErrNotFound, b.first, b.first+len(b.lines)-1, env.short(cfg.Path))
		}
		backup = backupPath(env, cfg)
		env.say("HexRex will remove these lines from %s:", env.short(cfg.Real))
		env.say("")
		env.sayAll("  ", b.lines)
		env.say("")
		env.say("Backup: %s", env.short(backup))
	}
	var doomed []string
	if o.Purge {
		if doomed, err = purgeList(env, dir); err != nil {
			return err
		}
		if len(doomed) == 0 {
			env.say("There are no stored HexRex files in %s", env.short(dir))
		} else {
			env.say("It will also delete these from %s, including your favorites:", env.short(dir))
			env.sayAll("  ", doomed)
			if slices.Contains(doomed, "mine/") {
				env.say("mine/ holds the themes you made. There is no other copy, except of those you saved in Rex or exported.")
			}
		}
		for _, other := range dirs[1:] {
			if names, err := purgeList(env, other); err == nil && len(names) > 0 {
				env.say("HexRex also keeps files in %s, which stay. To delete them too, run this afterward:", env.short(other))
				env.say("  HEXREX_STATE_DIR=%s hexrex uninstall --purge", shellQuote(other))
			}
		}
	}
	if o.DryRun {
		env.say("This was a dry run. Nothing was changed.")
		return nil
	}
	if found.Block == nil && len(doomed) == 0 {
		return nil
	}
	if yes, err := env.confirm(o, "Go ahead?"); err != nil || !yes {
		return err
	}

	// The lock also keeps HexRex from opening while files are deleted.
	unlocked := false
	if _, err := os.Stat(dir); err == nil {
		st, err := store.Open(dir)
		var unlock func()
		if err == nil {
			unlock, err = st.Lock()
		}
		switch {
		case err == nil:
			unlocked = true
			defer unlock()
			if o.Purge { // locking can add the lock file, and rename a damaged one
				if doomed, err = purgeList(env, dir); err != nil {
					return err
				}
			}
		case o.Purge && errors.Is(err, store.ErrLocked):
			return errors.New("HexRex is open. Close it first. Nothing was changed")
		case o.Purge:
			return err
		}
	}

	if found.Block != nil {
		before, err := cli.ConfigCheck(ctx, cfg.Path)
		if err != nil {
			return err
		}
		_, err = edit(ctx, env, cli, cfg, removeBlock(cfg.Data, found.Block), backup, func(after rex.Check) error {
			// A config that was already broken must not trap anyone.
			if !after.OK && (before.OK || len(after.Problems) > len(before.Problems)) {
				return problems("Rex didn't accept the config without HexRex:", after)
			}
			return nil
		})
		if err != nil {
			return err
		}
		env.say("Removed from your Rex config.")
		saidBackup(env, cfg, backup)
	}
	var failed error
	if found.Block != nil {
		reload(ctx, env, cli, false)
	}

	keepRecovery := false
	if unlocked {
		if err := preview.Recover(ctx, filepath.Join(dir, store.RecoveryFile)); err != nil {
			env.say("Some panes may still show preview colors: %v", err)
			keepRecovery = true
		}
	}
	for _, other := range dirs[1:] { // after this, nothing remembers a state_dir
		if _, err := RestoreIn(ctx, other); err != nil {
			env.say("Some panes may still show preview colors: %v", err)
		}
	}
	listLeftThemes(ctx, env, c, dir) // before the files it compares with go
	if o.Purge {
		failed = errors.Join(failed, purge(env, dir, doomed, keepRecovery))
	} else {
		for i, kept := range dirs {
			if _, err := os.Stat(kept); err != nil {
				continue
			}
			env.say("Your favorites and own themes are kept in %s. To delete them too, run:", env.short(kept))
			if i == 0 {
				env.say("  hexrex uninstall --purge")
			} else {
				env.say("  HEXREX_STATE_DIR=%s hexrex uninstall --purge", shellQuote(kept))
			}
		}
	}
	if in, err := FindInstall(env); err == nil && in.Homebrew {
		env.say("Last step: brew uninstall hexrex")
	}
	return failed
}

// RestoreIn resets the panes that the recovery file in a state folder lists.
// found is false if there is no such file.
func RestoreIn(ctx context.Context, dir string) (found bool, err error) {
	path := filepath.Join(dir, store.RecoveryFile)
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	st, err := store.Open(dir)
	if err != nil {
		return true, err
	}
	unlock, err := st.Lock()
	if err != nil {
		return true, err
	}
	defer unlock()
	return true, preview.Recover(ctx, path)
}

func purgeList(env Env, dir string) ([]string, error) {
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) || dir == "/" || dir == filepath.Clean(env.Home) || realFolder(dir) == realFolder(env.Home) {
		return nil, fmt.Errorf("the state folder is %s, so HexRex won't delete anything in it", env.short(dir))
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	var out []string
	for _, e := range entries {
		switch name := e.Name(); name {
		case store.ThemesDir, store.DownloadsDir, store.MineDir:
			out = append(out, name+"/")
		case store.StateFile, store.LockFile, store.PendingFile, store.EscFile, store.RecoveryFile, store.RecoveryFile + ".damaged":
			out = append(out, name)
		default:
			if strings.HasPrefix(name, store.StateFile+".damaged-") || strings.HasPrefix(name, ".state-") && strings.HasSuffix(name, ".tmp") {
				out = append(out, name)
			}
		}
	}
	return out, err
}

func purge(env Env, dir string, names []string, keepRecovery bool) error {
	var failed error
	for _, name := range names {
		if keepRecovery && strings.HasPrefix(name, store.RecoveryFile) {
			env.say("Kept %s", env.short(filepath.Join(dir, name)))
			continue
		}
		// This removes a link itself, never what it points to.
		failed = errors.Join(failed, os.RemoveAll(filepath.Join(dir, strings.TrimSuffix(name, "/"))))
	}
	if failed != nil {
		return failed
	}
	env.say("Deleted HexRex's stored files.")
	if os.Remove(dir) != nil {
		env.say("%s is kept, because it holds other files.", env.short(dir))
	}
	return nil
}

// listLeftThemes tells about themes that HexRex added to Rex. Nothing but
// Rex's own settings can delete those.
func listLeftThemes(ctx context.Context, env Env, c rex.Client, dir string) {
	ours := map[string][]theme.Theme{}
	folders, _ := os.ReadDir(filepath.Join(dir, store.ThemesDir))
	for _, folder := range folders {
		files, _ := os.ReadDir(filepath.Join(dir, store.ThemesDir, folder.Name()))
		for _, file := range files {
			f, err := os.Open(filepath.Join(dir, store.ThemesDir, folder.Name(), file.Name()))
			if err != nil {
				continue
			}
			if t, err := theme.ParseGhostty(file.Name(), f); err == nil {
				name := theme.CleanText(file.Name())
				ours[name] = append(ours[name], t)
			}
			f.Close()
		}
	}
	if len(ours) == 0 || c == nil {
		return
	}
	now := c.Settings(ctx)
	if !now.ThemesKnown {
		env.say("HexRex couldn't read which themes are saved in Rex. Look in Rex Settings > Themes, under Custom Themes.")
		return
	}
	var left []string
	for _, s := range now.Themes {
		for _, t := range ours[s.Name] {
			if s.Colors.Name != "" && s.Colors.Background == t.Background && s.Colors.Foreground == t.Foreground && s.Colors.ANSI == t.ANSI {
				line := s.Name
				if s.ID == now.Light || s.ID == now.Dark {
					line += " (in use now)"
				}
				left = append(left, line)
				break
			}
		}
	}
	if len(left) == 0 {
		return
	}
	env.say("These themes stay in Rex:")
	env.sayAll("  ", left)
	env.say("To delete one, open Rex Settings > Themes, find it under Custom Themes, and choose Delete from its menu.")
}

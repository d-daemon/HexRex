package setup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/d-daemon/hexrex/internal/rex"
)

// Tests use this to fail or interrupt an edit at a chosen step.
var atStep = func(string) error { return nil }

var errChanged = errors.New("init.lua changed while you were deciding, so nothing was changed. Run the command again")

// backupPath is a name that isn't taken yet.
func backupPath(env Env, cfg Config) string {
	base := cfg.Real + ".hexrex-" + env.Now().Format("20060102-150405")
	path := base + ".bak"
	for i := 2; ; i++ {
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
			return path
		}
		path = fmt.Sprintf("%s-%d.bak", base, i)
	}
}

func backups(cfg Config) []string {
	entries, _ := os.ReadDir(filepath.Dir(cfg.Real)) // not Glob: the folder's name could hold a *
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), filepath.Base(cfg.Real)+".hexrex-") && strings.HasSuffix(e.Name(), ".bak") {
			out = append(out, e.Name())
		}
	}
	return out
}

func makeBackup(path string, cfg Config) error {
	if err := atStep("backup"); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, cfg.Mode)
	if err != nil {
		return err
	}
	_, err = f.Write(cfg.Data)
	err = errors.Join(err, f.Chmod(cfg.Mode), f.Sync(), f.Close())
	if err != nil {
		return err
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, cfg.Data) {
		return errors.Join(err, errors.New("the backup doesn't match your config"))
	}
	return nil
}

// replace swaps in new contents in one step. path must not be a link.
func replace(path string, data []byte, mode fs.FileMode) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".init.lua.hexrex-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(f.Name())
		}
	}()
	_, err = f.Write(data)
	if err = errors.Join(err, f.Chmod(mode), f.Sync(), f.Close(), atStep("write")); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// makeFolders creates a folder and its parents, and returns the new ones,
// innermost first.
func makeFolders(dir string) ([]string, error) {
	var made []string
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil || d == filepath.Dir(d) {
			break
		}
		made = append(made, d)
	}
	return made, os.MkdirAll(dir, 0o700)
}

// edit replaces the config, lets accept judge the result, and puts the
// original back if anything goes wrong.
func edit(ctx context.Context, env Env, cli RexCLI, cfg Config, data []byte, backup string, accept func(rex.Check) error) (rex.Check, error) {
	now, err := FindConfig(env)
	if err != nil {
		return rex.Check{}, err
	}
	if now.Exists != cfg.Exists || now.Real != cfg.Real || !bytes.Equal(now.Data, cfg.Data) {
		return rex.Check{}, errChanged
	}
	// From here until the check is done, a signal must not leave a half
	// finished change behind.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)

	mode := cfg.Mode
	var made []string
	if cfg.Exists {
		if err := makeBackup(backup, cfg); err != nil {
			return rex.Check{}, fmt.Errorf("couldn't make a backup, so nothing was changed: %w", err)
		}
	} else {
		mode = 0o600
		if made, err = makeFolders(filepath.Dir(cfg.Real)); err != nil {
			removeEmpty(made)
			return rex.Check{}, err
		}
	}
	if err := replace(cfg.Real, data, mode); err != nil {
		removeEmpty(made)
		return rex.Check{}, fmt.Errorf("couldn't change %s, so it's as it was: %w", env.short(cfg.Real), err)
	}
	err = atStep("check")
	var check rex.Check
	if err == nil {
		if check, err = cli.ConfigCheck(ctx, cfg.Path); err == nil {
			err = accept(check)
		}
	}
	select {
	case s := <-signals:
		err = errors.Join(err, fmt.Errorf("stopped by a signal (%v)", s))
	default:
	}
	if err == nil {
		return check, nil
	}
	if back := putBack(env, cfg, data, backup, made); back != nil {
		return check, errors.Join(err, back)
	}
	env.say("Your config is back to how it was.")
	if cfg.Exists {
		if again, e := cli.ConfigCheck(ctx, cfg.Path); e != nil || !again.OK {
			env.say("Rex still reports a problem with it. Your backup is %s", env.short(backup))
		}
	}
	return check, err
}

// putBack undoes an edit, unless someone changed the file since.
func putBack(env Env, cfg Config, wrote []byte, backup string, made []string) error {
	now, err := os.ReadFile(cfg.Real)
	if err != nil || !bytes.Equal(now, wrote) {
		text := "init.lua changed again, so HexRex left it alone."
		if cfg.Exists {
			text += fmt.Sprintf(" To restore the backup, run: cp %s %s", shellQuote(backup), shellQuote(cfg.Real))
		}
		return errors.Join(err, errors.New(text))
	}
	if cfg.Exists {
		return replace(cfg.Real, cfg.Data, cfg.Mode)
	}
	err = os.Remove(cfg.Real)
	removeEmpty(made)
	return err
}

func removeEmpty(folders []string) {
	for _, d := range folders {
		os.Remove(d) // fails if it isn't empty, as it should
	}
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

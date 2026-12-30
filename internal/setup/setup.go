package setup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/d-daemon/hexrex/internal/rex"
)

const ourActions = 1 // that the plugin defines

func problems(what string, c rex.Check) error {
	text := what
	for _, p := range c.Problems {
		text += "\n  " + p
	}
	return errors.New(text)
}

func Setup(ctx context.Context, env Env, cli RexCLI, o Options) error {
	cfg, err := FindConfig(env)
	if err != nil {
		return err
	}
	found, err := findLoaded(ctx, cfg, cli)
	if err != nil {
		return err
	}
	gone := "" // a file that the block needs, if it was deleted or moved
	if found.Block != nil {
		gone = found.Block.missing(env)
	}
	switch {
	case gone != "":
	case found.Block != nil:
		env.say("HexRex is already set up in %s, at line %d. Nothing was changed.", env.short(cfg.Path), found.Block.first)
		uses := env.full(found.Block.programPath())
		if in, err := FindInstall(env); err == nil && uses != "" && realFolder(uses) != realFolder(in.Program) {
			env.say("Rex uses the copy at %s. To use this one instead, run uninstall and then setup from %s", env.short(uses), env.short(in.Program))
		}
		return nil
	case found.Rexpkg > 0:
		env.say("rexpkg already loads HexRex. Nothing was changed.")
		return nil
	case found.Line > 0:
		env.say("Line %d of %s already loads HexRex. Nothing was changed.", found.Line, env.short(cfg.Path))
		return nil
	case found.Server:
		env.say("Rex already has HexRex loaded, but %s doesn't mention it. Nothing was changed.", env.short(cfg.Path))
		env.say("If you just removed it, run: rex config reload")
		return nil
	}
	install, err := FindInstall(env)
	if err != nil {
		return err
	}
	if cli == nil {
		return fmt.Errorf("%w, and HexRex needs it to check the change. Install Rex first", rex.ErrNotFound)
	}
	before := rex.Check{OK: true}
	if cfg.Exists {
		if before, err = cli.ConfigCheck(ctx, cfg.Path); err != nil {
			return err
		}
		if !before.OK {
			return problems("your Rex config already has errors. Fix them first, then run setup again:", before)
		}
	}

	lines, backup, question, added := blockLines(install), "", "Add these lines?", ourActions
	data := addBlock(cfg.Data, lines)
	if cfg.Exists {
		backup = backupPath(env, cfg)
	}
	if b := found.Block; b != nil {
		var ok bool
		if lines, ok = b.moveTo(install); !ok {
			return fmt.Errorf("the HexRex lines in %s need %s, which is gone, and they were edited by hand. Run hexrex uninstall, then hexrex setup", env.short(cfg.Path), env.short(gone))
		}
		data, question = b.replace(cfg.Data, lines), "Change these lines?"
		if _, err := os.Stat(b.pluginPath()); err == nil {
			added = 0 // Rex loads it already, and only the program is gone
		}
		env.say("The HexRex lines in %s need %s, which is gone. HexRex will change them to:", env.short(cfg.Path), env.short(gone))
	} else if cfg.Exists {
		env.say("HexRex will add these lines to the end of %s:", env.short(cfg.Path))
	} else {
		env.say("You have no Rex config yet. HexRex will create %s with these lines:", env.short(cfg.Path))
	}
	if cfg.Exists && cfg.Real != cfg.Path {
		env.say("That's a link. The file that changes is %s", env.short(cfg.Real))
	}
	env.say("")
	env.sayAll("  ", lines)
	env.say("")
	if backup != "" {
		env.say("Backup: %s", env.short(backup))
	}
	if install.Fragile {
		env.say("Warning: HexRex is in %s. If you move or delete it, HexRex stops working in Rex.", env.short(install.Program))
	}
	if o.DryRun {
		env.say("This was a dry run. Nothing was changed.")
		return nil
	}
	if yes, err := env.confirm(o, question); err != nil || !yes {
		return err
	}

	check, err := edit(ctx, env, cli, cfg, data, backup, func(c rex.Check) error {
		switch {
		case !c.OK:
			return problems("Rex didn't accept the change. If your config ends with a return statement, paste the lines above it by hand. Rex said:", c)
		case c.Actions >= 0 && before.Actions >= 0 && c.Actions != before.Actions+added:
			return fmt.Errorf("Rex accepted the file, but HexRex didn't load: expected %d new actions, got %d", added, c.Actions-before.Actions)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if found.Block != nil {
		env.say("Changed.")
	} else {
		env.say("Added.")
	}
	if check.Actions < 0 || before.Actions < 0 {
		env.say("Rex accepted the file, but HexRex couldn't confirm that the plugin loads.")
	}
	saidBackup(env, cfg, backup)
	reload(ctx, env, cli, true)
	env.say("Open the command palette in Rex and choose HexRex: Browse Themes.")
	return nil
}

func saidBackup(env Env, cfg Config, backup string) {
	if backup == "" {
		return
	}
	env.say("Backup: %s", env.short(backup))
	if n := len(backups(cfg)); n > 5 {
		env.say("There are %d HexRex backups in that folder. You can delete old ones.", n)
	}
}

// The config is changed by now, so a failure here is only worth a notice. Rex
// may not even be running.
func reload(ctx context.Context, env Env, cli RexCLI, want bool) {
	if err := cli.ConfigReload(ctx); err != nil {
		env.say("Rex didn't reload its config: %v", err)
		env.say("If Rex is open, run this in it: rex config reload")
		return
	}
	names, err := cli.Actions(ctx)
	if err == nil && slices.Contains(names, "hexrex") != want {
		env.say("Rex reloaded, but the change isn't there. Its server may use another config file.")
		env.say("Check REX_CONFIG in the environment of the Rex server.")
	}
}

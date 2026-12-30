package setup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/store"
)

const (
	testedRex  = "1.0.1"
	checkLimit = 5 * time.Second
)

type level string

const (
	good level = "ok"
	warn level = "warn"
	bad  level = "fail"
)

// Doctor looks for problems and changes nothing. ok is false if a check
// failed. Warnings don't count.
func Doctor(ctx context.Context, env Env, cli RexCLI, c rex.Client) (ok bool, err error) {
	ok = true
	say := func(l level, text string, fixes ...string) {
		ok = ok && l != bad
		env.say("%-5s %s", l, text)
		env.sayAll("      ", fixes)
	}
	limited := func(f func(context.Context)) {
		ctx, cancel := context.WithTimeout(ctx, checkLimit)
		defer cancel()
		f(ctx)
	}

	exe := realFolder(env.Exe)
	say(good, "HexRex "+env.Version+", "+env.short(exe))
	for _, dir := range filepath.SplitList(env.Getenv("PATH")) {
		other := realFolder(filepath.Join(dir, "hexrex"))
		if info, err := os.Stat(other); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 && other != exe {
			say(warn, "Another hexrex is on your PATH: "+env.short(other), "The plugin starts its own copy, so this matters only when you type hexrex.")
			break
		}
	}

	if cli == nil {
		say(bad, "The rex program wasn't found", "Install Rex, or open HexRex from inside Rex.")
	} else {
		limited(func(ctx context.Context) {
			switch v, err := cli.Version(ctx); {
			case err != nil:
				say(warn, "Rex's version couldn't be read: "+err.Error())
			case v != testedRex:
				say(warn, "Rex "+v+": HexRex wasn't tested with this version, only with "+testedRex)
			default:
				say(good, "Rex "+v)
			}
		})
	}

	cfg, cfgErr := FindConfig(env)
	var found Loaded
	switch {
	case cfgErr != nil:
		say(bad, "Rex config: "+cfgErr.Error())
	case !cfg.Exists:
		say(warn, "There's no Rex config at "+env.short(cfg.Path))
	case cli == nil:
		say(warn, "Rex config: "+env.short(cfg.Path)+" can't be checked without rex")
	default:
		limited(func(ctx context.Context) {
			switch check, err := cli.ConfigCheck(ctx, cfg.Path); {
			case err != nil:
				say(warn, "Rex config: the check didn't work: "+err.Error())
			case !check.OK:
				say(bad, "Rex config: "+env.short(cfg.Path)+" has errors", append(check.Problems, "Run: rex config check")...)
			default:
				say(good, "Rex config: "+env.short(cfg.Path))
			}
		})
	}
	if cfgErr == nil {
		limited(func(ctx context.Context) {
			if found, err = findLoaded(ctx, cfg, cli); err != nil {
				say(bad, "Plugin: "+err.Error())
				return
			}
			pluginChecks(env, found, cli != nil, say)
		})
	}

	limited(func(ctx context.Context) {
		switch {
		case c == nil:
			return
		default:
			if _, _, err := c.CurrentThemes(ctx); err != nil {
				say(warn, "Rex's theme settings can't be read, so only one way of saving is offered")
			} else {
				say(good, "Rex's theme settings can be read")
			}
		}
		state, _ := c.RemoteControl(ctx)
		say(good, "Remote Control: "+map[rex.State]string{rex.On: "on", rex.Off: "off"}[state]+map[bool]string{true: "unknown"}[state == rex.Unknown]+". It isn't needed for saving")
	})

	dir, dirErr := stateDir(env)
	if dirErr != nil {
		say(bad, "Stored files: "+dirErr.Error())
		return ok, nil
	}
	if _, err := os.Lstat(filepath.Join(dir, "recovery.json")); err == nil && !store.InUse(dir) {
		say(warn, "A closed HexRex left some panes in preview colors", "Run: hexrex restore")
	} else {
		say(good, "No leftover preview colors")
	}
	info, statErr := os.Stat(dir)
	switch {
	case errors.Is(statErr, fs.ErrNotExist):
		say(good, "Stored files: none yet")
	case statErr != nil || !info.IsDir():
		say(bad, "Stored files: "+env.short(dir)+" isn't a usable folder")
	case syscall.Access(dir, 2) != nil: // W_OK
		say(bad, "Stored files: "+env.short(dir)+" can't be written")
	case info.Mode().Perm()&0o077 != 0:
		say(warn, "Stored files: other people on this Mac can look in "+env.short(dir), "Run: chmod 700 "+env.short(dir))
	default:
		say(good, "Stored files: "+env.short(dir))
	}
	return ok, nil
}

func pluginChecks(env Env, found Loaded, haveRex bool, say func(level, string, ...string)) {
	inBlock := ""
	if found.Block != nil {
		inBlock = strings.Join(found.Block.lines, "\n")
	}
	switch plugin := ""; {
	case found.Block != nil && (found.Rexpkg > 0 || found.Line > 0):
		other, line := "a line you added", found.Line
		if found.Rexpkg > 0 {
			other, line = "the rexpkg copy", found.Rexpkg
		}
		used := "the copy from hexrex setup"
		if line > found.Block.first {
			used = other
		}
		fixes := []string{"Rex uses " + used + ", because it comes last in init.lua.", "To keep the rexpkg copy, run: hexrex uninstall",
			"To keep the other, run: rexpkg remove hexrex"}
		if found.Rexpkg == 0 {
			fixes = []string{fixes[0], fmt.Sprintf("Remove line %d, or run: hexrex uninstall", line)}
		}
		say(warn, "HexRex is loaded twice", fixes...)
	case found.Block != nil:
		if plugin = found.Block.pluginPath(); plugin != "" {
			if _, err := os.Stat(plugin); err != nil {
				say(bad, "The plugin file is missing: "+env.short(plugin), "Install HexRex again, or run: hexrex uninstall")
				break
			}
		}
		say(good, "Plugin: added by hexrex setup")
	case found.Rexpkg > 0:
		say(good, "Plugin: loaded by rexpkg")
	case found.Line > 0:
		say(good, fmt.Sprintf("Plugin: loaded at line %d of your config", found.Line))
	case found.Server:
		say(warn, "Rex has the plugin loaded, but your config doesn't mention it", "Run: rex config reload")
	default:
		say(bad, "Rex doesn't load the plugin", "Run: hexrex setup")
	}
	if strings.Contains(inBlock, "/Cellar/") {
		say(warn, "Your config names a versioned Homebrew folder, which breaks at the next upgrade", "Run: hexrex uninstall, then hexrex setup")
	}
	if found.inConfig() && haveRex {
		if found.Server {
			say(good, "Rex has the plugin loaded")
		} else {
			say(warn, "Rex isn't running, or hasn't loaded the plugin yet", "In Rex, run: rex config reload")
		}
	}
}

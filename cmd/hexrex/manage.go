package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/setup"
)

// manage runs setup, uninstall and doctor.
func manage(name string, args []string, stdout, stderr io.Writer) int {
	var o setup.Options
	for _, a := range args {
		switch {
		case a == "--dry-run" && name != "doctor":
			o.DryRun = true
		case a == "--yes" && name != "doctor":
			o.Yes = true
		case a == "--purge" && name == "uninstall":
			o.Purge = true
		default:
			fmt.Fprintf(stderr, "hexrex %s doesn't take %q\n\n%s", name, a, usage)
			return exitUsage
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return fail(stderr, err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fail(stderr, err)
	}
	env := setup.Env{Home: home, Getenv: os.Getenv, Exe: exe, Version: version, Now: time.Now, In: os.Stdin, Out: stdout,
		IsTerm: term.IsTerminal(os.Stdin.Fd())}
	// Without rex, each command says what it can't do.
	var cli setup.RexCLI
	if c, err := rex.NewCLI(rex.Options{}); err == nil {
		cli = c
	}
	var client rex.Client
	if c, err := rex.New(rex.Options{ClientID: os.Getenv("HEXREX_CLIENT"), OwnBlock: os.Getenv("REX_BLOCK")}); err == nil {
		client = c
	}
	ctx := context.Background()
	switch name {
	case "setup":
		err = setup.Setup(ctx, env, cli, o)
	case "uninstall":
		err = setup.Uninstall(ctx, env, cli, client, o)
	default:
		var ok bool
		if ok, err = setup.Doctor(ctx, env, cli, client); err == nil && !ok {
			return exitFail
		}
	}
	switch {
	case errors.Is(err, setup.ErrUsage):
		fail(stderr, err)
		return exitUsage
	case err != nil:
		return fail(stderr, err)
	}
	return exitOK
}

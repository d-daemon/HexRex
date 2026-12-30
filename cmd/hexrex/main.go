package main

import (
	"fmt"
	"io"
	"os"
)

var version = "dev" // set at build time with -ldflags "-X main.version=..."

const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
)

const usage = `Usage:
  hexrex                                          browse themes
  hexrex restore                                  put pane colors back after a crash
  hexrex setup [--dry-run] [--yes]                add HexRex to Rex
  hexrex uninstall [--dry-run] [--yes] [--purge]  remove HexRex from Rex
  hexrex doctor                                   check the installation
  hexrex version                                  show the version
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return browse(stdout, stderr)
	}
	switch args[0] {
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
		return exitOK
	case "version", "--version":
		if len(args) > 1 {
			fmt.Fprint(stderr, usage)
			return exitUsage
		}
		fmt.Fprintln(stdout, "hexrex", version)
		return exitOK
	case "restore":
		if len(args) > 1 {
			fmt.Fprint(stderr, usage)
			return exitUsage
		}
		return restore(stdout, stderr)
	case "setup", "uninstall", "doctor":
		return manage(args[0], args[1:], stdout, stderr)
	default:
		// %q keeps control characters away from the terminal.
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return exitUsage
	}
}

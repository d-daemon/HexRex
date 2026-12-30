// Package setup adds HexRex to Rex's config, removes it, and finds problems.
package setup

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/d-daemon/hexrex/internal/rex"
)

// Env is everything the commands take from the outside, so that tests never
// touch the real thing.
type Env struct {
	Home    string
	Getenv  func(string) string
	Exe     string // path of the running program
	Version string // of the running program
	Now     func() time.Time
	In      io.Reader
	Out     io.Writer
	IsTerm  bool // whether a person can answer a question
}

// RexCLI is what the commands need from the rex program. *rex.CLI is one.
type RexCLI interface {
	ConfigCheck(ctx context.Context, path string) (rex.Check, error)
	ConfigReload(ctx context.Context) error
	Actions(ctx context.Context) ([]string, error)
	Version(ctx context.Context) (string, error)
}

// Options are the command line flags.
type Options struct{ DryRun, Yes, Purge bool }

// ErrUsage means the command can't run the way it was started.
var ErrUsage = errors.New("wrong usage")

// short shows the home folder as ~.
func (e Env) short(path string) string {
	if e.Home != "" && (path == e.Home || strings.HasPrefix(path, e.Home+"/")) {
		path = "~" + path[len(e.Home):]
	}
	return rex.CleanLine(path)
}

// say prints one cleaned line.
func (e Env) say(format string, args ...any) {
	fmt.Fprintln(e.Out, rex.CleanLine(fmt.Sprintf(format, args...)))
}

func (e Env) sayAll(indent string, lines []string) {
	for _, l := range lines {
		e.say("%s%s", indent, l)
	}
}

// confirm asks a question. Only y or yes means yes.
func (e Env) confirm(o Options, question string) (bool, error) {
	if o.Yes {
		return true, nil
	}
	if !e.IsTerm {
		return false, fmt.Errorf("%w: nobody can answer here. Add --yes to go ahead, or --dry-run to only look", ErrUsage)
	}
	fmt.Fprintf(e.Out, "%s [y/N] ", question)
	line, err := bufio.NewReader(e.In).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true, nil
	}
	e.say("Nothing was changed.")
	return false, nil
}

func (e Env) path(name string) string {
	if v := e.Getenv(name); filepath.IsAbs(v) {
		return v
	}
	return ""
}

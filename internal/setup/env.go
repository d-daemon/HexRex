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

type Env struct {
	Home    string
	Getenv  func(string) string
	Exe     string
	Version string
	Now     func() time.Time
	In      io.Reader
	Out     io.Writer
	IsTerm  bool
}

type RexCLI interface {
	ConfigCheck(ctx context.Context, path string) (rex.Check, error)
	ConfigReload(ctx context.Context) error
	Actions(ctx context.Context) ([]string, error)
	Version(ctx context.Context) (string, error)
}

type Options struct{ DryRun, Yes, Purge bool }

var ErrUsage = errors.New("wrong usage")

func (e Env) short(path string) string {
	if e.Home != "" && (path == e.Home || strings.HasPrefix(path, e.Home+"/")) {
		path = "~" + path[len(e.Home):]
	}
	return rex.CleanLine(path)
}

// full replaces ~ at the start of a path, as the plugin does.
func (e Env) full(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		return e.Home + path[1:]
	}
	return path
}

func (e Env) say(format string, args ...any) {
	fmt.Fprintln(e.Out, rex.CleanLine(fmt.Sprintf(format, args...)))
}

func (e Env) sayAll(indent string, lines []string) {
	for _, l := range lines {
		e.say("%s%s", indent, l)
	}
}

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

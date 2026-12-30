package setup

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Loaded says how HexRex gets into Rex. More than one can be true.
type Loaded struct {
	Block  *block // our own lines
	Rexpkg int    // line that loads rexpkg, if rexpkg loads HexRex
	Line   int    // a line the user wrote
	Server bool   // the running Rex server has the action
}

func (l Loaded) inConfig() bool { return l.Block != nil || l.Rexpkg > 0 || l.Line > 0 }

var (
	requiresRexpkg = regexp.MustCompile(`\brequire\s*\(?\s*["']rexpkg["']`)
	rexpkgLoadsUs  = regexp.MustCompile(`\bload_plugin\s*\(\s*"hexrex"`)
)

func findLoaded(ctx context.Context, cfg Config, cli RexCLI) (Loaded, error) {
	var l Loaded
	b, err := findBlock(cfg.Data)
	if err != nil {
		return l, err
	}
	l.Block = b
	rest := bytes.Clone(cfg.Data)
	if b != nil { // blank it, but keep the line numbers
		for i := b.from; i < b.to; i++ {
			if rest[i] != '\n' {
				rest[i] = ' '
			}
		}
	}
	// rexpkg loads its plugins from a file of its own, beside init.lua.
	loader, _ := os.ReadFile(filepath.Join(filepath.Dir(cfg.Path), "rexpkg", "init.lua"))
	viaRexpkg := rexpkgLoadsUs.MatchString(withoutComments(string(loader)))
	for i, line := range strings.Split(withoutComments(string(rest)), "\n") {
		if viaRexpkg && l.Rexpkg == 0 && requiresRexpkg.MatchString(line) {
			l.Rexpkg = i + 1
		}
		if l.Line == 0 && strings.Contains(line, "hexrex") {
			l.Line = i + 1
		}
	}
	if cli != nil {
		names, err := cli.Actions(ctx) // Rex may not be running
		l.Server = err == nil && slices.Contains(names, "hexrex")
	}
	return l, nil
}

var longOpen = regexp.MustCompile(`^\[(=*)\[`)

// withoutComments blanks Lua comments and keeps the line breaks.
func withoutComments(s string) string {
	var b strings.Builder
	blank := func(t string) {
		b.WriteString(strings.Repeat("\n", strings.Count(t, "\n")))
	}
	// long returns the length of a [[...]] at the start of t, or 0.
	long := func(t string) int {
		m := longOpen.FindStringSubmatch(t)
		if m == nil {
			return 0
		}
		end := "]" + m[1] + "]"
		if i := strings.Index(t, end); i >= 0 {
			return i + len(end)
		}
		return len(t)
	}
	for len(s) > 0 {
		n := 1
		switch {
		case strings.HasPrefix(s, "--"):
			if n = long(s[2:]); n > 0 {
				n += 2
			} else if n = strings.IndexByte(s, '\n'); n < 0 {
				n = len(s)
			}
			blank(s[:n])
			s = s[n:]
			continue
		case s[0] == '"' || s[0] == '\'':
			for n < len(s) && s[n] != s[0] && s[n] != '\n' {
				if s[n] == '\\' {
					n++
				}
				n++
			}
			n = min(n+1, len(s))
		case s[0] == '[':
			n = max(1, long(s))
		}
		b.WriteString(s[:n])
		s = s[n:]
	}
	return b.String()
}

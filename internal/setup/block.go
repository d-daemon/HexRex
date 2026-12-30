package setup

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	startMark = "-- >>> hexrex >>>"
	endMark   = "-- <<< hexrex <<<"
)

// blockLines loads the plugin with require. Rex's app fetches its shortcuts
// again only if the hash of the config changes. That covers init.lua and what
// it requires, but not dofile, so an updated plugin would keep its old keys.
func blockLines(install Install) []string {
	dir, file := filepath.Split(install.Plugin)
	load := []string{
		"  local path = package.path",
		"  package.path = " + luaString(dir+"?.lua;") + " .. path",
		"  local ok, hexrex = pcall(require, " + luaString(strings.TrimSuffix(file, ".lua")) + ")",
		"  package.path = path",
	}
	if strings.ContainsAny(dir, "?;") { // these have a meaning in package.path
		load = []string{"  local ok, hexrex = pcall(dofile, " + luaString(install.Plugin) + ")"}
	}
	lines := []string{
		startMark,
		`-- Added by "hexrex setup". To remove it, run "hexrex uninstall".`,
		"do",
	}
	lines = append(lines, load...)
	return append(lines,
		"  if ok then pcall(hexrex.setup, { bin = "+luaString(install.Program)+" }) end",
		"end",
		endMark,
	)
}

func luaString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := range len(s) {
		switch c := s[i]; {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < ' ' || c == 0x7f:
			fmt.Fprintf(&b, `\%03d`, c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String() + `"`
}

// addBlock puts the lines at the end of a config. It adds one newline before
// them, unless the config is empty.
func addBlock(data []byte, lines []string) []byte {
	nl := "\n"
	if i := bytes.IndexByte(data, '\n'); i > 0 && data[i-1] == '\r' {
		nl = "\r\n"
	}
	out := bytes.Clone(data)
	if len(out) > 0 {
		out = append(out, nl...)
	}
	return append(out, strings.Join(lines, nl)+nl...)
}

type block struct {
	from, to int
	first    int
	lines    []string
}

func findBlock(data []byte) (*block, error) {
	var b *block
	open, at, n := false, 0, 0
	for _, raw := range bytes.SplitAfter(data, []byte("\n")) {
		n++
		line := strings.TrimRight(string(raw), "\r\n")
		if line == startMark {
			if b != nil {
				return nil, fmt.Errorf("init.lua has a second HexRex block at line %d. The first is at line %d. Remove one by hand", n, b.first)
			}
			b, open = &block{from: at, first: n}, true
		}
		if line == endMark && !open {
			return nil, fmt.Errorf("init.lua has the end of a HexRex block at line %d, but not its start. Remove it by hand", n)
		}
		if open {
			b.lines = append(b.lines, line)
		}
		at += len(raw)
		if line == endMark {
			b.to, open = at, false
		}
	}
	if open {
		return nil, fmt.Errorf("the HexRex block at line %d of init.lua has no end. Remove it by hand", b.first)
	}
	return b, nil
}

func (b *block) replace(data []byte, lines []string) []byte {
	old, nl := data[b.from:b.to], "\n"
	if bytes.Contains(old, []byte("\r\n")) {
		nl = "\r\n"
	}
	text := strings.Join(lines, nl)
	if bytes.HasSuffix(old, []byte("\n")) {
		text += nl
	}
	return slices.Concat(data[:b.from], []byte(text), data[b.to:])
}

func removeBlock(data []byte, b *block) []byte {
	before, after := data[:b.from], data[b.to:]
	nl := "\n" // the one that addBlock put before the block
	if bytes.Contains(data[b.from:b.to], []byte("\r\n")) {
		nl = "\r\n"
	}
	cut := bytes.TrimSuffix(before, []byte(nl))
	// If someone added lines below, keep them on a line of their own.
	if len(after) == 0 || bytes.HasSuffix(cut, []byte("\n")) {
		before = cut
	}
	return append(bytes.Clone(before), after...)
}

var (
	dofilePath  = regexp.MustCompile(`dofile, "([^"\\]+)"`)
	program     = regexp.MustCompile(`\bbin = "([^"\\]+)"`)
	requirePath = regexp.MustCompile(`package\.path = "([^"\\?]+)\?\.lua;"[^\n]*\n.*require, "([^"\\]+)"`)
)

func (b *block) programPath() string {
	if m := program.FindStringSubmatch(strings.Join(b.lines, "\n")); m != nil {
		return m[1]
	}
	return ""
}

// moveTo returns the lines with the paths of another install, and keeps
// everything else, such as options. ok is false if someone changed the lines
// too much for that.
func (b *block) moveTo(install Install) (lines []string, ok bool) {
	text := strings.Join(b.lines, "\n")
	put := func(re *regexp.Regexp, group int, value string) {
		if m := re.FindStringSubmatchIndex(text); m != nil {
			quoted := luaString(value)
			text = text[:m[2*group]] + quoted[1:len(quoted)-1] + text[m[2*group+1]:]
		}
	}
	dir, file := filepath.Split(install.Plugin)
	put(program, 1, install.Program)
	put(dofilePath, 1, install.Plugin)
	if !strings.ContainsAny(dir, "?;") {
		put(requirePath, 1, dir)
		put(requirePath, 2, strings.TrimSuffix(file, ".lua"))
	}
	b = &block{lines: strings.Split(text, "\n")}
	return b.lines, b.pluginPath() == install.Plugin && b.programPath() == install.Program
}

// missing returns the first file of the block that's gone, or "".
func (b *block) missing(env Env) string {
	for _, path := range []string{b.programPath(), b.pluginPath()} {
		if path == "" {
			continue
		}
		if _, err := os.Stat(env.full(path)); errors.Is(err, fs.ErrNotExist) {
			return path
		}
	}
	return ""
}

func (b *block) pluginPath() string {
	text := strings.Join(b.lines, "\n")
	if m := requirePath.FindStringSubmatch(text); m != nil {
		return m[1] + m[2] + ".lua"
	}
	if m := dofilePath.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	return ""
}

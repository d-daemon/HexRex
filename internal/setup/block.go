package setup

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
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

// block is where the marked lines are, from from up to to.
type block struct {
	from, to int
	first    int // line number
	lines    []string
}

// findBlock returns nil if there's no block.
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

// removeBlock takes out the block and the newline that addBlock put before it.
func removeBlock(data []byte, b *block) []byte {
	before, after := data[:b.from], data[b.to:]
	cut := bytes.TrimSuffix(bytes.TrimSuffix(before, []byte("\n")), []byte("\r"))
	// If someone added lines below, keep them on a line of their own.
	if len(after) == 0 || bytes.HasSuffix(cut, []byte("\n")) {
		before = cut
	}
	return append(bytes.Clone(before), after...)
}

var (
	dofilePath  = regexp.MustCompile(`dofile, "([^"\\]+)"`)
	requirePath = regexp.MustCompile(`package\.path = "([^"\\?]+)\?\.lua;"[^\n]*\n.*require, "([^"\\]+)"`)
)

// pluginPath is the plugin file that a block loads, or "" if that's unclear.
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

// Package preview shows a theme in open terminal panes and puts their colors
// back. It writes color codes to each pane's tty, as if the pane's own
// program had printed them.
package preview

import (
	"strconv"

	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	terminator = "\x1b\\"
	// These return a pane to Rex's current theme.
	resets = "\x1b]104\x1b\\\x1b]110\x1b\\\x1b]111\x1b\\\x1b]112\x1b\\\x1b]117\x1b\\\x1b]119\x1b\\"

	maxChunk = 1000
)

func code(kind string, c theme.RGB) string { return "\x1b]" + kind + ";" + c.Hex() + terminator }

// paintFor returns the codes that show a theme. Each chunk ends at the end of
// a code, so that other output is less likely to land inside one. The first
// chunk holds the most visible colors.
func paintFor(t theme.Theme) [][]byte {
	first := []byte(code("10", t.Foreground) + code("11", t.Background) + code("12", t.Cursor) + code("17", t.SelectionBG) + code("19", t.SelectionFG))
	chunks := [][]byte{first}
	for i, c := range t.Palette256() {
		next := code("4;"+strconv.Itoa(i), c)
		last := len(chunks) - 1
		if i == 16 || len(chunks[last])+len(next) > maxChunk {
			chunks = append(chunks, nil)
			last++
		}
		chunks[last] = append(chunks[last], next...)
	}
	return chunks
}

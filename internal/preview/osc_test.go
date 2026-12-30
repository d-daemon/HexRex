package preview

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/d-daemon/hexrex/internal/theme"
)

var update = flag.Bool("update", false, "rewrite the stored sample")

func sample(n uint8) theme.Theme {
	t := theme.Theme{
		ID: fmt.Sprint(n), Name: "Example",
		Foreground: theme.RGB{R: 0xf0, G: n}, Background: theme.RGB{R: 0x10, G: n}, Cursor: theme.RGB{R: 0xc0, G: n},
		SelectionBG: theme.RGB{R: 0x50, G: n}, SelectionFG: theme.RGB{R: 0x60, G: n},
		Extra: map[int]theme.RGB{20: {R: 1, G: 2, B: 3}},
	}
	for i := range t.ANSI {
		t.ANSI[i] = theme.RGB{R: uint8(i), G: n, B: 0xab}
	}
	return t
}

func TestPaint(t *testing.T) {
	chunks := paintFor(sample(7))
	all := bytes.Join(chunks, nil)
	const golden = "testdata/paint.golden"
	if *update {
		if err := os.WriteFile(golden, all, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil || !bytes.Equal(all, want) {
		t.Errorf("the paint differs from %s (%v)", golden, err)
	}
	if len(all) != 4312 {
		t.Errorf("%d bytes, want 4312", len(all))
	}
	start := "\x1b]10;#f00700\x1b\\\x1b]11;#100700\x1b\\\x1b]12;#c00700\x1b\\\x1b]17;#500700\x1b\\\x1b]19;#600700\x1b\\\x1b]4;0;#0007ab\x1b\\"
	if !strings.HasPrefix(string(all), start) {
		t.Errorf("starts with %q", all[:len(start)])
	}
	palette := sample(7).Palette256()
	for i, c := range palette {
		if n := strings.Count(string(all), fmt.Sprintf("\x1b]4;%d;%s\x1b\\", i, c.Hex())); n != 1 {
			t.Errorf("color %d appears %d times", i, n)
		}
	}
	if !strings.Contains(string(all), "\x1b]4;20;#010203\x1b\\") {
		t.Error("the theme's own color 20 is missing")
	}
	for i, c := range chunks {
		if len(c) > 1000 || !bytes.HasPrefix(c, []byte("\x1b]")) || !bytes.HasSuffix(c, []byte("\x1b\\")) {
			t.Errorf("chunk %d has %d bytes or a cut code", i, len(c))
		}
	}
	if !bytes.Contains(chunks[0], []byte("\x1b]4;15;")) {
		t.Error("the first chunk lacks the first 16 colors")
	}
}

func TestResets(t *testing.T) {
	if resets != "\x1b]104\x1b\\\x1b]110\x1b\\\x1b]111\x1b\\\x1b]112\x1b\\\x1b]117\x1b\\\x1b]119\x1b\\" {
		t.Errorf("%q", resets)
	}
}

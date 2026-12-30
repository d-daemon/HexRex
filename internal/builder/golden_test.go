package builder

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/d-daemon/hexrex/internal/theme"
)

// golden.json comes from the prototype. testdata/make_golden.py says how. Light
// themes have had rules of their own since the owner found the prototype's
// dull, so only their text and comments must still match.
func TestGolden(t *testing.T) {
	b, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		BG      string
		Accents []string
		Colors  []string
		Text    string
		Good    bool
		N       int
		Dark    bool
	}
	if err := json.Unmarshal(b, &cases); err != nil || len(cases) != 1005 {
		t.Fatalf("%d cases, %v", len(cases), err)
	}
	slots := []Slot{Red, Green, Yellow, Blue, Magenta, Cyan, BrightBlack, BrightRed, BrightGreen, BrightYellow, BrightBlue, BrightMagenta, BrightCyan}
	for _, c := range cases {
		var accents []theme.RGB
		for _, a := range c.Accents {
			accents = append(accents, hex(a))
		}
		p, r, err := Start(hex(c.BG), accents)
		if err != nil {
			t.Fatal(err)
		}
		for i, s := range slots {
			if !c.Dark && s != BrightBlack {
				continue
			}
			if got := p.Colors[s]; got != hex(c.Colors[i]) {
				t.Errorf("%s %v: %s is %s, want #%s", c.BG, c.Accents, s, got.Hex(), c.Colors[i])
			}
		}
		if p.Colors[Foreground] != hex(c.Text) || r.ContrastOK != c.Good || c.Dark && r.RedGreenSteps != c.N || r.Dark != c.Dark {
			t.Errorf("%s %v: text %s, %+v, want %+v", c.BG, c.Accents, p.Colors[Foreground].Hex(), r, c)
		}
	}
}

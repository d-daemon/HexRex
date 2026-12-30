package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/d-daemon/hexrex/internal/builder"
	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/mine"
	"github.com/d-daemon/hexrex/internal/theme"
)

func TestReviewThemes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("HEXREX_STATE_DIR", filepath.Join(home, "chosen"))
	t.Setenv("XDG_STATE_HOME", "")
	dir := filepath.Join(home, "review")
	for range 2 { // running it again replaces the same themes
		if err := write(dir, time.Unix(1e9, 0)); err != nil {
			t.Fatal(err)
		}
	}
	lib, err := mine.Open(dir)
	if err != nil || len(lib.List()) != 20 || lib.List()[0].Name != "01 Dark, blue" {
		t.Fatal(err, len(lib.List()))
	}
	for _, bad := range []string{filepath.Join(home, ".local/state/hexrex"), filepath.Join(home, "chosen")} {
		if write(bad, time.Now()) == nil {
			t.Errorf("wrote to %s", bad)
		}
		if _, err := os.Stat(bad); err == nil {
			t.Errorf("made %s", bad)
		}
	}
	other := filepath.Join(home, "other")
	l, _ := mine.Open(other)
	e := lib.List()[0]
	e.ID = mine.NewID()
	if err := l.Save(e); err != nil {
		t.Fatal(err)
	}
	if write(other, time.Now()) == nil {
		t.Error("wrote into a folder with other themes")
	}
}

func TestSpecialCases(t *testing.T) {
	made, err := themes(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := theme.ParseHex(inputs[17].accents[0]); color.ToLCH(c).C > .03 {
		t.Error("the gray accent isn't gray")
	}
	kinds := func(p builder.Palette) map[builder.WarningKind]bool {
		out := map[builder.WarningKind]bool{}
		for _, w := range builder.Check(p) {
			out[w.Kind] = true
		}
		return out
	}
	p := made[18].Palette
	if !p.Locked[builder.Red] || !p.Locked[builder.Green] || !kinds(p)[builder.RedGreen] {
		t.Errorf("red and green: %v %v", p.Locked, kinds(p))
	}
	if !kinds(made[19].Palette)[builder.MidTone] {
		t.Error("the background isn't mid-tone")
	}
}

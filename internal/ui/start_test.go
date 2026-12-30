package ui

import (
	"testing"

	"github.com/d-daemon/hexrex/internal/builder"
	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/theme"
)

func locks(p builder.Palette) string {
	out := ""
	for _, s := range builder.Order() {
		if p.Locked[s] {
			out += s.String() + " "
		}
	}
	return out
}

func TestPickAFewColors(t *testing.T) {
	x := newMaker(t)
	x.keys("n").sees("New theme")
	x.keys("enter").sees("Pick a background")
	calls := shows(x)
	x.keys("down")
	if shows(x) != calls+1 {
		t.Error("moving should preview")
	}
	x.keys("enter").sees("Main color")
	x.keys("enter").sees("No second color")
	x.keys("enter")
	e := x.ed()
	x.want("locks", locks(e.s.palette), "background blue ")
	x.want("background", e.s.palette.Colors[builder.Background].Hex(), backgrounds[1].c.Hex())
	if !e.s.autoFill || e.base != nil {
		t.Error("auto-fill should be on, and the work kept")
	}

	// Typed colors, with two accents, one of them gray.
	x = newMaker(t)
	x.keys("n", "enter", "#").typeText("ffffff").keys("enter")
	x.keys("#").typeText("cc3333").keys("enter")
	x.keys("#").typeText("888888").keys("enter")
	e = x.ed()
	x.want("locks", locks(e.s.palette), "background red blue ")
	x.sees("Gray has no clear hue, so HexRex used it for blue.")
}

func TestPickAMidTone(t *testing.T) {
	x := newMaker(t)
	x.keys("n", "enter", "#").typeText("777777").keys("enter").sees("Text will be hard to read")
	x.keys("esc").sees("Pick a background")
	x.keys("#").typeText("777777").keys("enter", "end", "enter").sees("Main color")
	x.keys("enter", "enter")
	x.want("kept", x.ed().s.palette.Colors[builder.Background].Hex(), "#777777")
}

func TestEscGoesBackOneStep(t *testing.T) {
	x := newMaker(t)
	x.keys("n", "enter", "enter", "enter").sees("Second color")
	x.keys("esc").sees("Main color")
	x.keys("esc").sees("Pick a background")
	x.keys("esc").sees("New theme")
	x.keys("esc")
	if x.overlay != nil || len(x.deps.Mine.List()) != 0 {
		t.Error("nothing should be left")
	}
	if !sameTheme(x.wanted, x.current) {
		t.Error("the highlighted theme should show again")
	}
	x.keys("n", "down", "down", "enter").sees("Start from a theme")
	x.keys("esc").sees("New theme")
	x.keys("up", "enter").sees("Dark or light?")
	x.keys("enter").sees("Color 1 of 22")
	x.keys("esc").sees("Dark or light?")
	x.tick()
	if len(x.deps.Mine.List()) != 0 {
		t.Error("nothing should be kept")
	}
}

func TestColorByColor(t *testing.T) {
	x := newMaker(t)
	x.keys("n", "down", "enter", "end", "enter") // light
	e := x.ed()
	if !e.now().Theme().Light {
		t.Error("it should be light")
	}
	x.keys("enter", "tab") // keep the background, skip the text
	x.sees("Color 3 of 22")
	x.keys("#").typeText("cc3333").keys("enter").sees("Color 3 of 22")
	x.keys("enter")
	x.want("locks", locks(e.s.palette), "background red ")
	x.keys("esc", "tab")
	x.want("skipping gives a color back", locks(e.s.palette), "background ")
	for range 18 {
		x.keys("tab")
	}
	x.sees("Color 22 of 22")
	x.keys("enter")
	if e.walking {
		t.Error("it should end in the full editor")
	}
	x.want("locks", locks(e.s.palette), "background selected text ")

	x = newMaker(t)
	x.keys("n", "down", "enter", "enter", "e", "down").sees("My Theme")
	x.want("full editor", x.ed().slot().String(), "text")
}

func TestStartFromATheme(t *testing.T) {
	x := newMaker(t, func(d *Deps) {
		extra := made("extra", "Extra", false, 0)
		extra.Extra = map[int]theme.RGB{20: {R: 1}}
		d.Catalog = catalog.New(catalog.File{Themes: append(testThemes(), extra)})
	})
	x.keys("n", "end", "enter").typeText("dune").keys("enter")
	e := x.ed()
	dune, _ := x.deps.Catalog.ByID("dune")
	if e.s.palette != builder.FromTheme(dune) || e.s.autoFill || locks(e.s.palette) != "" {
		t.Error("it should start with the same colors, none of them marked")
	}
	x.want("based on", e.entry.BasedOn+", "+e.entry.Name, "Dune, Dune copy")
	x.keys("]")
	after := e.s.palette
	after.Colors[builder.Background] = dune.Background
	if after.Colors != builder.FromTheme(dune).Colors {
		t.Error("the other colors should stay")
	}
	x.keys("esc").open("all").keys("/").typeText("extra").keys("down")
	x.want("found", x.listed(), "extra")
	x.keys("e").sees("Yours will use the standard ones.")
	x.want("e goes straight to the editor", x.ed().entry.BasedOn, "Extra")
}

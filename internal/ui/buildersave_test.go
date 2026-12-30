package ui

import (
	"testing"

	"github.com/d-daemon/hexrex/internal/builder"
	"github.com/d-daemon/hexrex/internal/rex"
)

func TestSaveAMadeTheme(t *testing.T) {
	x := newMaker(t)
	e := x.starts(startPalette().With(builder.Red, rgb("cc4444")))
	id := e.entry.ID
	x.keys("s").sees("Name your theme")
	for range 10 {
		x.keys("backspace")
	}
	x.keys("enter").sees("A theme needs a name.")
	x.typeText("Night/Shift")
	if _, _, _, ok := x.offered(); ok {
		t.Fatal("the name box offered a save")
	}
	x.keys("enter")
	if _, _, _, ok := x.offered(); ok {
		t.Fatal("the Enter that ends the name must not save")
	}
	got, ok := x.deps.Mine.Saved(id)
	if !ok || got.Name != "Night/Shift" || got.Palette != e.s.palette {
		t.Fatalf("it should be in Mine first: %+v", got)
	}
	x.sees("> Use as your dark theme")
	x.sees("Only keep it in Mine")
	x.tick().rexEnter(false)
	x.slots("old-light", "FAKE-1")
	x.want("name in Rex", x.rex.Themes[0].Name, "Night-Shift")
	x.want("recent", recents(x), id)
	x.keys("enter")
	if x.overlay != nil || x.showing {
		t.Error("the original colors should show")
	}

	// Again, with one color changed.
	x.run(x.edit(got.Theme()))
	x.keys("down", "down", "]", "s").sees("Rex will keep the earlier version too.")
	x.sees("Night/Shift 2")
	x.keys("enter").tick().rexEnter(false)
	x.slots("old-light", "FAKE-2")
	if len(x.deps.Mine.List()) != 1 {
		t.Error("it's still one theme in Mine")
	}
}

func TestSaveAsLightAndPair(t *testing.T) {
	x := newMaker(t)
	other := x.starts(startPalette()).entry
	other.Name = "Other"
	if err := x.deps.Mine.Save(other); err != nil {
		t.Fatal(err)
	}
	light, _ := builder.Fill(builder.Blank(false))
	x.starts(light)
	x.keys("s", "enter").tick()
	x.keys("down", "enter").sees("> Other") // the pair, and one of the user's own
	x.lacks("My Theme\n")
	x.keys("enter").tick().rexEnter(false)
	x.keys("enter")
	x.tick()
	x.slots("FAKE-1", "FAKE-2")

	x = newMaker(t)
	x.starts(startPalette())
	x.keys("s", "enter").tick()
	x.keys("down", "down").sees("> Use as your light theme")
	x.rexEnter(false).tick().rexEnter(false) // Rex needs a second step for this
	x.want("light", x.rex.Light, "FAKE-1")
}

func TestNoDraftAfterSaving(t *testing.T) {
	x := newMaker(t)
	x.starts(startPalette())
	x.keys("]", "s", "enter").tick() // the draft's timer fires after the save
	x.keys("esc")
	if err := x.drafts.flush(); err != nil { // as when quitting
		t.Fatal(err)
	}
	if l := reopened(t, x.harness).List(); len(l) != 1 || l[0].Draft {
		t.Errorf("%+v", l)
	}
}

func TestKeepOnlyInMine(t *testing.T) {
	x := newMaker(t)
	x.starts(startPalette())
	x.keys("s", "enter").tick()
	x.keys("end", "down", "down", "down", "down").sees("> Only keep it in Mine")
	if _, _, _, ok := x.offered(); ok {
		t.Error("this choice needs nothing from Rex")
	}
	x.rexEnter(false)
	x.sees("Kept in Mine.")
	if x.overlay != nil || len(x.rex.Themes) != 0 || x.deps.Mine.List()[0].Draft {
		t.Error("it should only be in Mine")
	}
	if !sameTheme(x.wanted, x.current) {
		t.Error("the highlighted theme should show again")
	}
}

func TestFailedSaveStaysInMine(t *testing.T) {
	for name, change := range map[string]func(*saver){
		"canceled":   func(x *saver) { x.keys("esc") },
		"Rex failed": func(x *saver) { x.tick().rexEnter(true).keys("esc") },
		"Remote off": func(x *saver) { x.deps.Loaded = false; x.tick(); x.rex.Remote = rex.Off; x.keys("enter", "enter") },
	} {
		x := newMaker(t)
		x.starts(startPalette())
		x.keys("s", "enter")
		change(x)
		if l := reopened(t, x.harness).List(); len(l) != 1 || l[0].Draft || l[0].Palette != startPalette() {
			t.Errorf("%s: %+v", name, l)
		}
	}
}

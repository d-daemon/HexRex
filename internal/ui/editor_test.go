package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/d-daemon/hexrex/internal/builder"
	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/mine"
	"github.com/d-daemon/hexrex/internal/theme"
)

// newMaker is a saver with the builder on.
func newMaker(t *testing.T, change ...func(*Deps)) *saver {
	t.Helper()
	return newSaver(t, append([]func(*Deps){func(d *Deps) {
		lib, err := mine.Open(d.Store.Dir())
		if err != nil {
			t.Fatal(err)
		}
		d.Mine = lib
	}}, change...)...)
}

func (x *saver) ed() *editor {
	x.t.Helper()
	e, ok := x.overlay.(*editor)
	if !ok {
		x.t.Fatalf("the editor isn't open, but %T:\n%s", x.overlay, plain(x.screen()))
	}
	return e
}

// starts opens the editor on a palette, with auto-fill on.
func (x *saver) starts(p builder.Palette) *editor {
	x.t.Helper()
	e := mine.Entry{ID: mine.NewID(), Name: "My Theme", Palette: p, AutoFill: true}
	ed := newEditor(x.model, e, &e)
	x.overlay = ed
	x.run(ed.show())
	return ed
}

func shows(x *saver) int { return strings.Count(x.fake.calls(), "show") }

func (x *saver) lacks(text string) {
	x.t.Helper()
	if strings.Contains(plain(x.screen()), text) {
		x.t.Errorf("the screen shouldn't have %q:\n%s", text, plain(x.screen()))
	}
}

func TestEditorKeys(t *testing.T) {
	x := newMaker(t)
	e := x.starts(startPalette())
	color := func(s builder.Slot) theme.RGB { return e.s.palette.Colors[s] }
	x.keys("down", "down") // background, text, red
	x.want("slot", e.slot().String(), "red")

	for _, k := range []string{"[", "]", "{", "}", "-", "=", "_", "+", ",", ".", "<", ">"} {
		before, calls := color(builder.Red), shows(x)
		x.keys(k)
		if color(builder.Red) == before || shows(x) != calls+1 {
			t.Errorf("%s: %s to %s, with %d previews", k, before.Hex(), color(builder.Red).Hex(), shows(x)-calls)
		}
		if x.wanted.ANSI[1] != color(builder.Red) {
			t.Errorf("%s: the preview has other colors", k)
		}
	}
	x.keys("tab", "down") // sliders, strength
	x.want("slider", sliderNames[e.slider], "Strength")
	for _, k := range []string{"left", "right"} {
		before := color(builder.Red)
		x.keys(k)
		if color(builder.Red) == before {
			t.Errorf("%s does nothing on a slider", k)
		}
	}

	x.keys("tab") // suggestions
	x.keys("down", "enter")
	if color(builder.Red) != e.suggestions[1].Color && color(builder.Red) != e.s.palette.Colors[builder.Red] {
		t.Error("Enter should use the suggestion")
	}
	third := e.suggestions[2].Color
	x.keys("3")
	x.want("suggestion 3", color(builder.Red).Hex(), third.Hex())
	if !e.s.palette.Locked[builder.Red] {
		t.Error("a suggestion should count as the user's color")
	}
	x.sees("yours *")
	x.keys("l")
	x.sees("not yours")
	x.keys("u").want("undo", color(builder.Red).Hex(), third.Hex())
	x.keys("U").sees("not yours")
	x.keys("a").sees("auto-fill off")
	x.keys("a").sees("auto-fill on")

	x.keys("shift+tab", "shift+tab", "home", "#")
	x.sees("Color for red")
	before, calls := e.s.palette, shows(x)
	x.typeText("12345g").keys("enter")
	x.sees("That isn't a color")
	if e.s.palette != before || shows(x) != calls {
		t.Error("a bad value changed something")
	}
	x.keys("esc")
	if x.ed() != e || e.s.palette != before {
		t.Fatal("Esc should close only the box")
	}
	x.keys("#").typeText("#CC4444").keys("enter")
	x.want("typed", x.ed().s.palette.Colors[builder.Red].Hex(), "#cc4444")

	x.keys("c").sees("As it was when you opened it")
	x.want("compare shows the old colors", x.wanted.ANSI[1].Hex(), e.opened.Colors[builder.Red].Hex())
	x.keys("c")
	x.want("and back", x.wanted.ANSI[1].Hex(), "#cc4444")

	x.keys("?").sees("use a suggestion")
	x.keys("esc")
	calls = shows(x)
	x.keys("esc")
	if x.overlay != nil || !x.showing || shows(x) != calls+1 || !sameTheme(x.wanted, x.current) {
		t.Error("leaving should show the highlighted theme again")
	}
	x.sees("Kept as a draft in Mine.")
}

func TestEditorMouse(t *testing.T) {
	x := newMaker(t)
	e := x.starts(startPalette())
	find := func(text string) (int, int) {
		t.Helper()
		for y, l := range strings.Split(plain(x.screen()), "\n") {
			if at := strings.Index(l, text); at >= 0 {
				return width(l[:at]), y
			}
		}
		t.Fatalf("no %q on the screen", text)
		return 0, 0
	}
	px, py := find("green")
	x.send(click(px, py))
	x.want("clicked color", e.slot().String(), "green")
	px, py = find("Lightness")
	x.send(click(px+14, py))
	if l := e.s.exactOf(builder.Green).L; l > .1 {
		t.Errorf("a click near the left end gave a lightness of %.2f", l)
	}
	px, py = find("Strength")
	x.send(click(px+60, py))
	if c := e.s.exactOf(builder.Green); !c.InGamut() && c.Fit().C < c.C-.001 {
		t.Errorf("a click went past what screens can show: %+v", c)
	}
	px, py = find(e.suggestions[1].Label())
	want := e.suggestions[1].Color
	x.send(click(px, py))
	x.want("clicked suggestion", e.s.palette.Colors[builder.Green].Hex(), want.Hex())
}

func TestWarnings(t *testing.T) {
	x := newMaker(t)
	p := startPalette().With(builder.Red, rgb("402020"))
	e := x.starts(p)
	if len(e.warnings) == 0 || e.warnings[0].Slot != builder.Red {
		t.Fatalf("%+v", e.warnings)
	}
	x.sees("red: hard to read")

	x.keys("f") // red is the user's, so it asks
	x.sees("This changes a color you picked, #402020 to #")
	x.keys("n")
	if e.s.palette != p {
		t.Fatal("answering no changed something")
	}
	x.keys("F").sees("Colors you picked:")
	x.keys("esc")
	if e.s.palette != p {
		t.Fatal("Esc changed something")
	}
	x.keys("f", "y")
	if e.s.palette.Colors[builder.Red] == rgb("402020") || len(e.s.past) != 1 || !e.s.palette.Locked[builder.Red] {
		t.Error("answering yes should fix it, as one step")
	}
	x.keys("u")
	if e.s.palette != p {
		t.Error("undoing a fix")
	}
	x.keys("F", "y")
	if e.s.palette.Colors[builder.Red] == rgb("402020") || len(e.s.past) != 1 {
		t.Error("fix all")
	}
	x.keys("u")

	n := len(e.warnings)
	x.keys("m")
	if len(e.warnings) != n-1 {
		t.Error("m should hide the warning")
	}
	x.lacks("red: hard to read")
	e.goTo(2) // red
	x.keys("]", "[")
	if len(e.warnings) != n-1 {
		t.Error("the same colors again should stay hidden")
	}
	x.keys("]")
	x.sees("red: hard to read")
}

func TestFixOnlyTheOthers(t *testing.T) {
	x := newMaker(t)
	p := startPalette().With(builder.Red, rgb("402020"))
	p.Colors[builder.Cyan] = rgb("203030") // not picked by the user
	e := x.starts(p)
	x.keys("F").sees("Other colors:")
	x.keys("o")
	if e.s.palette.Colors[builder.Red] != rgb("402020") || e.s.palette.Colors[builder.Cyan] == rgb("203030") {
		t.Errorf("red %s, cyan %s", e.s.palette.Colors[builder.Red].Hex(), e.s.palette.Colors[builder.Cyan].Hex())
	}
	fixed := e.s.palette.Colors[builder.Cyan]
	x.keys("]") // changes the background, and refills
	x.want("a fixed color stays", e.s.palette.Colors[builder.Cyan].Hex(), fixed.Hex())
}

func TestFixedColorsStayFixed(t *testing.T) {
	x := newMaker(t)
	p := startPalette()
	p.Colors[builder.Cyan] = rgb("203030") // not picked by the user
	e := x.starts(p)
	x.keys("f")
	fixed := e.s.palette.Colors[builder.Cyan]
	if fixed == rgb("203030") || !e.s.palette.Locked[builder.Cyan] {
		t.Fatalf("cyan is %s, and must be marked, or the next refill would undo the fix", fixed.Hex())
	}
}

func TestMidToneBackground(t *testing.T) {
	x := newMaker(t)
	p, _ := builder.Fill(builder.Palette{}.With(builder.Background, rgb("777777")))
	e := x.starts(p)
	at := -1
	for i, w := range e.warnings {
		if w.Kind == builder.MidTone {
			at = i
		}
	}
	if at < 0 {
		t.Fatal("no warning")
	}
	e.warn = at
	x.keys("f").sees("Keep mine")
	x.keys("esc")
	x.want("Esc shows the theme again", x.wanted.Background.Hex(), "#777777")
	x.keys("f", "end", "enter") // keep mine
	x.want("kept", e.s.palette.Colors[builder.Background].Hex(), "#777777")
	x.lacks("no text is easy to read")
	e.hidden = map[builder.Warning]bool{}
	e.refresh()
	e.warn = at
	darker, _ := builder.BackgroundOffers(rgb("777777"))
	x.keys("f", "enter")
	x.want("darker", e.s.palette.Colors[builder.Background].Hex(), darker.Hex())
}

func TestRefill(t *testing.T) {
	x := newMaker(t)
	p := builder.FromTheme(made("a", "A", false, 0)).With(builder.Blue, rgb("7aa2f7"))
	e := x.starts(p)
	e.s.autoFill = false
	x.keys("r").sees("Refill the colors that aren't yours?")
	x.keys("n")
	if e.s.palette != p {
		t.Fatal("no should change nothing")
	}
	x.keys("r", "y")
	if want, _ := builder.Fill(p); e.s.palette != want || len(e.s.past) != 1 {
		t.Error("refill")
	}
	x.keys("r").sees("Nothing to refill")
}

func TestStaleFixIsShownAgain(t *testing.T) {
	x := newMaker(t)
	e := x.starts(startPalette().With(builder.Red, rgb("402020")))
	x.keys("f")
	e.s.palette = e.s.palette.With(builder.Red, rgb("302020")) // moved on meanwhile
	e.refresh()
	x.keys("y").sees("#302020 to #")
	x.want("not applied", e.s.palette.Colors[builder.Red].Hex(), "#302020")
}

func TestEditorSnapshots(t *testing.T) {
	light, _, _ := builder.Start(rgb("fafafa"), []theme.RGB{rgb("3366cc")})
	for name, p := range map[string]builder.Palette{"dark": startPalette().With(builder.Red, rgb("402020")), "light": light} {
		for _, size := range [][2]int{{120, 35}, {80, 24}, {50, 12}} {
			x := newMaker(t)
			x.send(resize(size[0], size[1]))
			x.starts(p)
			x.keys("down", "down", "tab")
			snapshot(t, x.harness, fmt.Sprintf("editor-%s-%dx%d", name, size[0], size[1]))
		}
	}
	x := newMaker(t, func(d *Deps) { d.NoColor = true })
	x.send(resize(80, 24))
	x.starts(startPalette().With(builder.Red, rgb("402020")))
	snapshot(t, x.harness, "editor-no-color")
	x.keys("F")
	snapshot(t, x.harness, "editor-fix-all")
	x.keys("esc", "?")
	x.send(resize(50, 12))
	snapshot(t, x.harness, "editor-help")
	x.keys("esc")
	x.send(resize(49, 12))
	x.sees("HexRex needs at least 50 by 12.")
}

func TestEditorFitsEverySize(t *testing.T) {
	x := newMaker(t, func(d *Deps) {
		d.Catalog = catalog.New(catalog.File{Themes: append(testThemes(), made("wide", strings.Repeat("漢", 50), false, 1))})
	})
	e := x.starts(startPalette().With(builder.Red, rgb("402020")).With(builder.Green, rgb("203020")))
	e.entry.Name = strings.Repeat("W漢", 30)
	screens := map[string][]string{"editor": nil, "fix all": {"F"}, "fix": {"f"}, "hex": {"#"}, "name": {"s"}, "export": {"x"}, "help": {"?"}}
	for name, keys := range screens {
		x.overlay = e
		x.keys(keys...)
		for _, w := range []int{50, 51, 64, 79, 80, 90, 121, 200} {
			for _, h := range []int{12, 13, 16, 23, 24, 40, 60} {
				x.send(resize(w, h))
				checkFits(t, x.harness, w, h)
			}
		}
		if t.Failed() {
			t.Fatal(name)
		}
	}
	x.overlay = newStartMenu(x.model)
	for _, keys := range [][]string{nil, {"enter"}, {"enter"}, {"enter"}, {"esc", "esc", "esc", "end", "enter"}} {
		x.keys(keys...)
		for _, size := range [][2]int{{50, 12}, {80, 24}, {200, 60}} {
			x.send(resize(size[0], size[1]))
			checkFits(t, x.harness, size[0], size[1])
		}
	}
}

// A bad theme must not hide the way out of it.
func TestEditorStaysReadable(t *testing.T) {
	p := startPalette()
	for i := range p.Colors {
		p.Colors[i] = rgb("202020")
	}
	x := newMaker(t)
	e := x.starts(p)
	e.s.autoFill = false
	for _, l := range strings.Split(x.screen(), "\n") {
		if !strings.HasPrefix(l, "\x1b[38;2;255;255;255m") {
			t.Fatalf("a line would be invisible: %q", l)
		}
	}
	p.Colors[builder.Foreground] = rgb("dddddd")
	x.starts(p)
	if strings.Contains(x.screen(), "\x1b[38;2") {
		t.Error("readable text needs no other color")
	}
}

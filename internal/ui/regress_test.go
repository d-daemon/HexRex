package ui

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/d-daemon/hexrex/internal/builder"
	"github.com/d-daemon/hexrex/internal/mine"
	"github.com/d-daemon/hexrex/internal/rex/rextest"
	"github.com/d-daemon/hexrex/internal/theme"
)

func bottom(x *saver) string {
	lines := strings.Split(plain(x.screen()), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

func TestStartingFromYourOwnThemeMakesACopy(t *testing.T) {
	x := newMaker(t)
	a := x.keep("Alpha", 10, false)
	x.keys("n", "down", "down", "enter").typeText("alpha").keys("enter")
	if e := x.ed().entry; e.ID == a.ID || e.Name != "Alpha copy" || e.Palette.Colors != a.Palette.Colors {
		t.Errorf("%+v", e)
	}
}

func TestEveryVisibleStepCanBeUndone(t *testing.T) {
	for v := 0; v < 256; v += 5 {
		for which := lightness; which < sliderCount; which++ {
			for _, tint := range []int{0, 2, 6} {
				s, now := testState(false)
				s.set(builder.Red, theme.RGB{R: uint8(v), G: uint8(v), B: uint8(min(255, v+tint))})
				start := s.version
				for range 6 {
					s.adjust(builder.Red, which, sliderStep[which])
					*now = now.Add(40 * time.Millisecond)
				}
				if s.version == start {
					continue
				}
				if s.undo(); s.version != start {
					t.Fatalf("%s from %d+%d: undo went too far", sliderNames[which], v, tint)
				}
			}
		}
	}
	s, _ := testState(false)
	s.set(builder.Red, theme.RGB{R: 100, G: 100, B: 106})
	s.set(builder.Green, rgb("00ff00"))
	s.undo()
	for range 6 {
		s.adjust(builder.Red, hue, 3)
	}
	if s.redo() {
		t.Error("a new change must clear redo")
	}
}

func TestTinyPaneHidesDialogs(t *testing.T) {
	for _, size := range [][2]int{{49, 24}, {43, 24}, {30, 10}, {80, 11}, {80, 3}, {80, 2}, {10, 3}} {
		x := newMaker(t)
		x.starts(startPalette())
		x.send(resize(size[0], size[1]))
		for y := range size[1] {
			x.send(click(1, y)) // this used to crash
		}
	}

	x := newMaker(t)
	a := x.keep("Alpha", 10, false)
	x.openMine().keys("home", "d")
	x.send(resize(20, 5))
	x.keys("enter", "y")
	if _, ok := x.deps.Mine.Get(a.ID); !ok {
		t.Error("a hidden dialog deleted a theme")
	}
	x.keys("esc")
	if x.overlay != nil {
		t.Error("Esc should still close it")
	}

	y := newSaver(t)
	y.keys("s").tick()
	if _, _, _, on := y.offered(); !on {
		t.Fatal("nothing on offer")
	}
	y.send(resize(20, 5))
	y.tick()
	if _, _, _, on := y.offered(); on {
		t.Error("on offer while hidden")
	}
	y.send(resize(100, 30))
	y.tick()
	if _, _, _, on := y.offered(); !on {
		t.Error("the offer didn't come back")
	}
}

func exportHome(t *testing.T) string {
	home := t.TempDir()
	t.Setenv("HOME", home)
	os.Mkdir(filepath.Join(home, "Downloads"), 0o700)
	return filepath.Join(home, "Downloads", "Alpha")
}

func TestExportWritesWhatIsShown(t *testing.T) {
	path := exportHome(t)
	x := newMaker(t)
	a := x.keep("Alpha", 10, false)
	x.st.ToggleFavorite(a.Theme())
	draft := a
	draft.Palette = a.Palette.With(builder.Background, rgb("440000"))
	x.deps.Mine.SaveDraft(draft)
	x.open(favoritesTab)
	x.keys("x", "enter")
	b, _ := os.ReadFile(path)
	if hex := x.current.Background.Hex(); !strings.Contains(string(b), hex) || strings.Contains(string(b), "440000") {
		t.Errorf("shown %s, exported:\n%s", hex, b)
	}
}

func TestTwoEntersDoNotReplaceAFile(t *testing.T) {
	path := exportHome(t)
	os.WriteFile(path, []byte("precious"), 0o600)
	x := newMaker(t)
	x.keep("Alpha", 10, false)
	x.openMine().keys("home", "x", "enter", "enter")
	if b, _ := os.ReadFile(path); string(b) != "precious" {
		t.Errorf("it's now %q", b)
	}
	x.keys("enter", "y")
	if b, _ := os.ReadFile(path); string(b) == "precious" {
		t.Error("y should replace it")
	}
}

func TestModeSwitchAfterTheOffer(t *testing.T) {
	x := newList(t)
	x.rex.Update(func(f *rextest.Fake) { f.MacLight = true })
	x.open("popular-light").tick()
	x.tick()
	x.rex.Update(func(f *rextest.Fake) { f.MacLight = false })
	x.rexEnter(false)
	x.sees("isn't in light mode yet")
	x.tick()
	x.tick()
	x.rexEnter(false)
	x.sees("Rex now stays in light mode")
}

func TestOffersAgeWhileTheMacSleeps(t *testing.T) {
	now := time.Now()
	for age, fresh := range map[time.Duration]bool{0: true, time.Minute: true, 6 * time.Minute: false, -time.Minute: false} {
		// Round(0) leaves only the wall time, as if the other clock had stopped.
		if p := (pending{offered: now.Round(0).Add(-age)}); p.old() == fresh {
			t.Errorf("%v old: fresh should be %v", age, fresh)
		}
	}
}

func TestFavoriteFinishesBehindTheEditor(t *testing.T) {
	x := newMaker(t)
	x.favorite("grove", "cinder")
	x.open(favoritesTab)
	_, cmd := x.Update(press("f"))
	x.keys("e")
	want := x.wanted.ID
	x.run(cmd)
	if x.wanted.ID != want {
		t.Errorf("previewing %s behind the editor for %s", x.wanted.ID, want)
	}
	x.keys("esc")
	x.want("list", x.listed(), "grove")
}

func TestStatusLine(t *testing.T) {
	if n := width(notPickedUp); n > 79 {
		t.Errorf("notPickedUp is %d wide and must fit in 80 columns", n)
	}
	x := newMaker(t)
	x.send(resize(200, 40))
	long := strings.Repeat("word ", 30) + "end"
	x.send(noteMsg(long + "\n\x1b]11;red\x07next"))
	if got := bottom(x); got != long+" ]11;rednext" {
		t.Errorf("%q", got)
	}
	x.keep("Alpha", 10, true)
	x.openMine().keys("home", "s")
	x.sees("This is a draft.")
	x.keys("/")
	if got := bottom(x); !strings.Contains(got, "Type to search") {
		t.Errorf("%q", got)
	}
}

// The list remembers Rex's settings for a few seconds. After the save menu
// changed them, Enter must not compare with the old ones: that looked like a
// failed save, and offered to put the old theme back.
func TestEnterRightAfterTheSaveMenu(t *testing.T) {
	x := newList(t)
	x.open("popular-light").tick() // the list reads the settings here
	x.keys("s").tick()
	x.keys("down")
	x.rexEnter(false)
	x.slots("FAKE-1", "old-dark")
	x.open("popular-dark").tick()
	x.rexEnter(false)
	x.slots("FAKE-1", "FAKE-2")
	if x.overlay != nil {
		t.Errorf("a save that worked looks failed:\n%s", plain(x.screen()))
	}
	x.sees("Using Aurora Night.")
}

// Saves in any order, from the list and the menu. Rex always does what it's
// told here, so each one must work and leave the other mode's theme alone.
func TestSavesInAnyOrder(t *testing.T) {
	for seed := range uint64(12) {
		r := rand.New(rand.NewPCG(seed, 1))
		x := newList(t)
		want := map[bool]string{true: "old-light", false: "old-dark"}
		var log []string
		for range 15 {
			x.open([]string{"popular-dark", "popular-light", "all", "recent"}[r.IntN(4)])
			for range r.IntN(4) {
				x.keys("down")
			}
			x.tick()
			sel, ok := x.selected()
			if !ok {
				continue
			}
			slot := sel.Light
			if r.IntN(2) == 0 {
				x.keys("s").tick()
				switch row := r.IntN(4); row {
				case 1, 2:
					slot = row == 1
					x.keys([]string{"down", "down"}[:row]...)
				case 3:
					log = append(log, "look at "+sel.ID)
					x.keys("esc")
					continue
				}
				log = append(log, fmt.Sprint("menu ", sel.ID, " light=", slot))
			} else {
				if x.quick.saved != nil {
					continue // it's the current theme already
				}
				log = append(log, "enter "+sel.ID)
			}
			x.rexEnter(false)
			if s, open := x.overlay.(*saveMenu); open && s.stage == saveNextStep && slot != sel.Light && !s.step.PutsBack() {
				x.tick().rexEnter(false)
			}
			if x.overlay != nil {
				t.Fatalf("seed %d: a save that worked looks failed after %q:\n%s", seed, log, plain(x.screen()))
			}
			var id string
			for _, s := range x.rex.Themes {
				if s.Colors.Background == sel.Background && s.Colors.ANSI == sel.ANSI && s.Colors.Foreground == sel.Foreground {
					id = s.ID
				}
			}
			want[slot] = id
			if id == "" || x.rex.Light != want[true] || x.rex.Dark != want[false] {
				t.Fatalf("seed %d: slots are %s and %s, want %v after %q", seed, x.rex.Light, x.rex.Dark, want, log)
			}
		}
	}
}

// Someone changes the light theme in Rex while the list waits for Enter on a
// dark one. That isn't a failed save, and their choice must stay.
func TestThemeChangedInRexMeanwhile(t *testing.T) {
	x := newList(t)
	x.open("popular-dark").tick()
	x.rex.Update(func(f *rextest.Fake) { f.Light = "their-choice" })
	x.rexEnter(false)
	x.slots("their-choice", "FAKE-1")
	if x.overlay != nil {
		t.Errorf("a save that worked looks failed:\n%s", plain(x.screen()))
	}
}

// A dark theme in the light slot takes two steps. The second must not undo a
// change that someone makes to the dark theme in Rex between them.
func TestSecondStepKeepsAChangeMadeInRex(t *testing.T) {
	x := newList(t)
	x.keys("s").tick()
	x.keys("down") // Aurora Night as the light theme
	x.rexEnter(false)
	x.tick()
	x.rex.Update(func(f *rextest.Fake) { f.Dark = "their-choice" })
	x.rexEnter(false)
	x.slots("FAKE-1", "their-choice")
	x.sees("Aurora Night is now your light theme.")
}

// After any edits, closing the editor or a signal must leave the work on disk
// exactly as it was on the screen. Colors the user picked change only when they
// edit that color, undo, or agree to it.
func TestEditsAlwaysReachTheDisk(t *testing.T) {
	keys := []string{"up", "down", "tab", "left", "right", "[", "]", "{", "}", "-", "=", ",", ".", "1", "3", "8", "enter", "l", "a", "r", "u", "U", "c", "f", "F", "m", "y", "n", "o", "tick"}
	asks := map[string]bool{"u": true, "U": true, "y": true, "o": true, "enter": true}
	for seed := range uint64(40) {
		r := rand.New(rand.NewPCG(seed, 2))
		x := newMaker(t)
		saved, _ := x.deps.Catalog.ByID([]string{"aurora-night", "aurora-day", "faint"}[r.IntN(3)])
		x.run(x.edit(saved))
		e := x.ed()
		var log []string
		for range 60 {
			k := keys[r.IntN(len(keys))]
			before, slot := e.s.palette, e.slot()
			log = append(log, k)
			if k == "tick" {
				x.tick()
			} else {
				x.keys(k)
			}
			for s, locked := range before.Locked {
				if locked && builder.Slot(s) != slot && !asks[k] && e.s.palette.Colors[s] != before.Colors[s] {
					t.Fatalf("seed %d: %s changed by itself after %q", seed, builder.Slot(s), log)
				}
			}
		}
		if _, editing := x.overlay.(*editor); !editing {
			x.keys("esc")
		}
		want := e.now()
		if seed%2 == 0 {
			x.keys("esc")
		} else if err := x.finish(time.Second); err != nil {
			t.Fatal(err)
		}
		lib, err := mine.Open(x.st.Dir())
		if err != nil {
			t.Fatal(err)
		}
		got, ok := lib.Get(want.ID)
		changed := want.Palette != e.base.Palette || want.AutoFill != e.base.AutoFill
		if ok != changed || ok && (got.Palette != want.Palette || got.AutoFill != want.AutoFill) {
			t.Fatalf("seed %d: on disk %v, changed %v, or different colors, after %q", seed, ok, changed, log)
		}
	}
}

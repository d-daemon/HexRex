package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/d-daemon/hexrex/internal/builder"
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

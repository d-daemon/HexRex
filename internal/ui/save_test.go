package ui

import (
	"context"
	"encoding/json"
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/rex/rextest"
	"github.com/d-daemon/hexrex/internal/save"
	"github.com/d-daemon/hexrex/internal/theme"
)

// saver is a screen with a fake Rex, and timers that the test sets off.
type saver struct {
	*harness
	rex    *rextest.Fake
	timers []tea.Msg
}

func newSaver(t *testing.T, change ...func(*Deps)) *saver {
	t.Helper()
	x := &saver{rex: &rextest.Fake{Light: "old-light", Dark: "old-dark", Remote: rex.On, Fail: map[string]error{}}}
	x.harness = newHarness(t, append([]func(*Deps){func(d *Deps) { d.Rex, d.BlockID, d.Loaded = x.rex, "block:own", true }}, change...)...)
	x.after = func(_ time.Duration, msg tea.Msg) tea.Cmd { x.timers = append(x.timers, msg); return nil }
	return x
}

func (x *saver) keys(keys ...string) *saver { x.t.Helper(); x.harness.keys(keys...); return x }

func (x *saver) typeText(s string) *saver { x.t.Helper(); x.harness.typeText(s); return x }

// tick sets off every timer that's running now.
func (x *saver) tick() *saver {
	x.t.Helper()
	due := x.timers
	x.timers = nil
	for _, msg := range due {
		x.send(msg)
	}
	return x
}

func (x *saver) file() string { return filepath.Join(x.st.Dir(), "pending.json") }

func (x *saver) offered() (imports int, light, dark string, ok bool) {
	b, err := os.ReadFile(x.file())
	if err != nil {
		return 0, "", "", false
	}
	var p struct {
		BlockID     string `json:"block_id"`
		Imports     []string
		Light, Dark string
	}
	if json.Unmarshal(b, &p) != nil || p.BlockID != "block:own" {
		x.t.Fatalf("pending.json: %s", b)
	}
	return len(p.Imports), p.Light, p.Dark, true
}

// rexEnter is an Enter as Rex handles it: the plugin takes the file, or the
// key goes to HexRex. ignore leaves out what Rex should have done.
func (x *saver) rexEnter(ignore bool) *saver {
	x.t.Helper()
	b, err := os.ReadFile(x.file())
	if err != nil {
		x.keys("enter")
		return x
	}
	os.Remove(x.file())
	var p struct {
		Imports     []string
		Light, Dark string
	}
	json.Unmarshal(b, &p)
	if !ignore {
		ctx := context.Background()
		for _, path := range p.Imports {
			if err := x.rex.Import(ctx, path); err != nil {
				x.t.Fatal(err)
			}
		}
		if p.Light != "" {
			x.rex.SetSlot(ctx, true, p.Light)
		}
		if p.Dark != "" {
			x.rex.SetSlot(ctx, false, p.Dark)
		}
	}
	return x.tick()
}

func (x *saver) slots(light, dark string) {
	x.t.Helper()
	x.want("slots", x.rex.Light+" "+x.rex.Dark, light+" "+dark)
}

func recents(x *saver) string {
	var ids []string
	for _, t := range x.st.Recents() {
		ids = append(ids, t.ID)
	}
	return strings.Join(ids, " ")
}

func TestSaveInItsOwnSlot(t *testing.T) {
	x := newSaver(t)
	x.keys("down", "down", "up", "up", "enter") // Aurora Night
	x.sees("> Use as your dark theme")
	x.sees("Use as a pair with Aurora Day")
	x.sees("Use as your light theme")
	if _, _, _, ok := x.offered(); ok {
		t.Error("offered before the wait was over")
	}
	x.tick().sees("Press Enter to save.")
	calls := x.fake.calls()
	x.rexEnter(false)
	x.slots("old-light", "FAKE-1")
	x.sees("Saved Aurora Night as your dark theme.")
	x.want("the panes are reset once, after the save", x.fake.calls(), calls+", restore")
	x.want("recent", recents(x), "aurora-night")
	x.keys("enter")
	if x.overlay != nil || x.showing {
		t.Error("any key should close the menu, with the original colors showing")
	}
}

func TestHeldEnterDoesNotSave(t *testing.T) {
	x := newSaver(t)
	x.keys("enter")
	for range 5 { // repeats arrive before the wait is over
		x.rexEnter(false)
		if _, _, _, ok := x.offered(); ok {
			t.Fatal("offered during a held Enter")
		}
	}
	if len(x.timers) != 6 {
		t.Errorf("%d timers", len(x.timers))
	}
	last := x.timers[5:]
	x.timers = x.timers[:5]
	x.tick() // the old waits do nothing
	if _, _, _, ok := x.offered(); ok {
		t.Error("an old timer ended the wait")
	}
	x.timers = last
	x.tick()
	if n, _, _, ok := x.offered(); !ok || n != 1 {
		t.Error("not offered after the wait")
	}
}

func TestOfferFollowsTheHighlight(t *testing.T) {
	x := newSaver(t)
	x.keys("enter")
	x.tick()
	check := func(what string, imports int, light, dark string) {
		t.Helper()
		n, l, d, ok := x.offered()
		if !ok || n != imports || l != light || d != dark {
			t.Errorf("%s: %d %q %q %v", what, n, l, d, ok)
		}
	}
	check("own slot", 1, "", "")
	x.keys("down")
	check("pair", 2, "", "")
	x.keys("down")
	check("other slot", 1, "", "old-dark")
	x.keys("down", "up", "up", "up")
	check("own slot again", 1, "", "")
	info, _ := os.Stat(x.file())
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
	x.keys("esc")
	if _, _, _, ok := x.offered(); ok || x.overlay != nil {
		t.Error("Esc should withdraw the offer and close")
	}
	x.tick()
	x.keys("enter", "ctrl+c")
	if _, err := os.Stat(x.file()); err == nil {
		t.Error("quitting should withdraw the offer")
	}
}

func TestQuittingWithdraws(t *testing.T) {
	x := newSaver(t)
	x.keys("enter")
	x.tick()
	x.gate.closeWithin(time.Second) // what a signal does
	if _, _, _, ok := x.offered(); ok {
		t.Error("still on offer")
	}
	x.keys("down")
	if _, _, _, ok := x.offered(); ok {
		t.Error("offered again after quitting began")
	}
}

func TestPairs(t *testing.T) {
	x := newSaver(t)
	x.keys("p")
	x.sees("> Use as a pair with Aurora Day")
	x.tick().rexEnter(false)
	x.slots("FAKE-1", "FAKE-2")
	x.sees("Saved Aurora Day as your light theme and Aurora Night as your dark theme.")
	x.want("recent", recents(x), "aurora-night aurora-day")

	// Cinder is dark and has no partner.
	x = newSaver(t)
	x.keys("down", "down", "down", "enter")
	x.tick()
	x.keys("down")
	x.sees("> Use as a pair, with a light theme you choose")
	x.tick().tick() // nothing is on offer, so nothing was taken
	x.sees("Press Enter to choose the other theme.")
	x.rexEnter(false)
	x.sees("Choose a light theme.")
	x.sees("> Aurora Day")
	x.keys("down", "down", "up", "k").sees("No themes match")
	x.keys("esc").typeText("bir").sees("> Birch")
	x.keys("enter").sees("> Use as a pair with Birch")
	x.tick().rexEnter(false)
	x.slots("FAKE-1", "FAKE-2")
	x.sees("Saved Birch as your light theme and Cinder as your dark theme.")

	// p goes straight to the list, and Esc goes back one step at a time.
	x = newSaver(t)
	x.keys("down", "down", "down", "p").sees("Choose a light theme.")
	x.keys("esc").sees("> Use as a pair, with")
	x.tick()
	x.keys("up")
	if n, _, _, ok := x.offered(); !ok || n != 1 {
		t.Error("the first choice isn't on offer")
	}
	x.rexEnter(false)
	x.slots("old-light", "FAKE-1")
}

func TestSecondStep(t *testing.T) {
	x := newSaver(t)
	x.keys("enter", "down", "down")
	x.tick().rexEnter(false)
	x.sees("Added to Rex. Press Enter again to use it as your light theme.")
	x.slots("old-light", "old-dark")
	if x.fake.calls() != "" || recents(x) != "" {
		t.Error("nothing is saved yet")
	}
	x.keys("enter") // a held Enter
	x.slots("old-light", "old-dark")
	x.tick().rexEnter(false)
	x.slots("FAKE-1", "old-dark")
	x.sees("Saved Aurora Night as your light theme.")

	x = newSaver(t)
	x.keys("enter", "down", "down")
	x.tick().rexEnter(false)
	x.keys("esc").sees("Added to Rex, but not in use.")
}

func TestPutBack(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the real time limit")
	}
	t.Parallel()
	x := newSaver(t)
	night, _ := x.deps.Catalog.ByID("aurora-night")
	x.rex.Themes = []rex.SavedTheme{{ID: "R", Name: "N", Colors: theme.Theme{Name: "N", Background: night.Background, Foreground: night.Foreground, ANSI: night.ANSI}}}
	x.keys("enter")
	x.sees("already in Rex")
	x.tick()
	x.rex.Light = "surprise"
	x.rexEnter(true) // 4 seconds
	x.sees("Added to Rex. Press Enter again")
	x.tick().rexEnter(true) // 4 more
	x.sees("That didn't work. Press Enter to put your themes back.")
	x.tick()
	x.keys("enter") // Rex didn't handle it
	x.sees(notPickedUp[:40])
	x.rexEnter(false)
	x.slots("old-light", "old-dark")
	x.sees("Your themes are back to what they were.")
	x.want("recent", recents(x), "")
}

func TestUnclearResults(t *testing.T) {
	result := func(res save.Result, err error) *saver {
		x := newSaver(t)
		x.keys("enter")
		x.tick()
		s := x.overlay.(*saveMenu)
		s.withdraw()
		s.stage = saveWorking
		x.send(saveResultMsg{s, res, err})
		return x
	}
	x := result(save.Result{Status: save.Unverified}, nil)
	x.sees("Rex was asked to save it, but HexRex couldn't check.")
	x.want("no reset", x.fake.calls(), "")
	x = result(save.Result{Status: save.Failed}, nil)
	x.sees("That didn't work. Your themes haven't changed.")
	x.sees("Custom Themes")
	x = result(save.Result{}, errors.New("a problem"))
	x.sees("Couldn't save: a problem")
	x = result(save.Result{Status: save.Failed, After: save.Slots{Light: "other", Dark: "old-dark"}, Next: &save.Request{Before: save.Slots{Light: "old-light", Dark: "old-dark"}}}, nil)
	x.keys("esc").sees("Not put back: your light theme changed.")
	for _, r := range []*saver{x} {
		if strings.Contains(plain(r.screen()), "Saved") {
			t.Error("claims a save")
		}
	}
}

func TestUnknownSlots(t *testing.T) {
	x := newSaver(t)
	x.rex.Fail["CurrentThemes"] = rex.ErrPrefsUnknown
	x.keys("p")
	x.sees("> Use as your dark theme")
	x.sees("other choices are off")
	if strings.Contains(plain(x.screen()), "pair") {
		t.Error("a pair can't be undone here")
	}
}

func TestStartedByHand(t *testing.T) {
	byHand := func(d *Deps) { d.Loaded = false }
	x := newSaver(t, byHand)
	x.keys("enter", "down", "down")
	x.tick()
	if _, _, _, ok := x.offered(); ok {
		t.Error("nobody would read the file")
	}
	x.keys("enter")
	x.slots("FAKE-1", "old-dark") // both steps at once
	x.sees("Saved Aurora Night as your light theme.")

	x = newSaver(t, byHand)
	x.rex.Remote = rex.Off
	x.keys("enter")
	x.tick()
	x.keys("enter").sees("Open it from Rex's command palette")
	x.want("no reset", x.fake.calls(), "")

	x = newSaver(t, byHand, func(d *Deps) { d.Rex = nil })
	x.keys("enter")
	x.tick()
	x.keys("enter").sees("Couldn't save: the rex program wasn't found")
}

func TestWrongMode(t *testing.T) {
	saved := func(now color.Color) string {
		x := newSaver(t)
		x.keys("enter")
		x.send(tea.BackgroundColorMsg{Color: color.White}) // not asked for yet
		x.tick().rexEnter(false)
		x.tick()
		if now != nil {
			x.send(tea.BackgroundColorMsg{Color: now})
		}
		return strings.Join(strings.Fields(plain(x.screen())), " ")
	}
	const hint = "Rex is probably in light mode"
	if s := saved(color.White); !strings.Contains(s, hint) || !strings.Contains(s, "Color Scheme") {
		t.Error(s)
	}
	for name, c := range map[string]color.Color{"the saved theme": color.RGBA{16, 16, 16, 255}, "no answer": nil} {
		if s := saved(c); strings.Contains(s, hint) {
			t.Errorf("%s: %s", name, s)
		}
	}
}

func TestSaveMenuFits(t *testing.T) {
	x := newSaver(t)
	x.keys("down", "down", "down", "enter")
	x.tick()
	sizes := func(what string) {
		t.Helper()
		for w := 50; w <= 130; w += 5 {
			for _, h := range []int{12, 18, 24, 45} {
				x.Update(resize(w, h))
				checkFits(t, x.harness, w, h)
			}
		}
		if t.Failed() {
			t.Fatal(what)
		}
	}
	sizes("menu")
	x.keys("down")
	x.tick()
	x.keys("enter")
	sizes("list")
	x.send(resize(50, 12))
	x.keys("down", "down", "down", "down", "down", "down")
	x.sees("> Harbor")
	x.keys("enter")
	x.tick().rexEnter(false)
	sizes("result")
}

func TestSaveSnapshots(t *testing.T) {
	x := newSaver(t)
	x.send(resize(80, 24))
	x.keys("enter")
	x.tick()
	snapshot(t, x.harness, "save-menu")
	x.rexEnter(false)
	snapshot(t, x.harness, "save-done")
	x = newSaver(t)
	x.send(resize(50, 12))
	x.keys("down", "down", "down", "p")
	snapshot(t, x.harness, "save-pick")
}

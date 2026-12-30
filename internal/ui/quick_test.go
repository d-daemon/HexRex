package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/save"
	"github.com/d-daemon/hexrex/internal/theme"
)

// newList is the list as the plugin opens it, with the first theme on offer.
func newList(t *testing.T) *saver {
	t.Helper()
	x := newSaver(t)
	x.quick.on = false // its timer started before the test's own timers
	x.send(nil)
	return x
}

func (x *saver) escGoesBack() bool {
	b, _ := os.ReadFile(filepath.Join(x.st.Dir(), "esc-goes-back"))
	return string(b) == "block:own"
}

// The owner's journey: open, choose, Enter, Esc. A light theme on a dark Mac.
func TestEnterThenEsc(t *testing.T) {
	x := newList(t)
	x.open("popular-light").keys("down").tick()
	x.rexEnter(false)
	x.slots("FAKE-1", "old-dark")
	x.want("scheme", x.rex.Scheme, "light")
	x.sees("Using Birch. Rex now stays in light mode.")
	x.want("recent", recents(x), "birch")
	if x.overlay != nil || x.showing {
		t.Error("nothing may pop up, and the saved theme should show, not a preview")
	}
	if x.escGoesBack() {
		t.Error("one Esc should leave")
	}
	x.keys("esc")
	if !x.quitting {
		t.Error("Esc didn't leave")
	}
}

func TestSaveSeveralInOneVisit(t *testing.T) {
	x := newList(t)
	x.tick().rexEnter(false)
	x.sees("Using Aurora Night.")
	x.tick()
	if _, _, _, ok := x.offered(); ok {
		t.Error("a held Enter would save it again")
	}
	x.keys("enter").sees("already your current theme")
	x.open("popular-light").tick().rexEnter(false)
	x.slots("FAKE-2", "FAKE-1")
	x.sees("Using Aurora Day.")
	x.want("previews", x.fake.calls(), "restore, show aurora-day, restore")
	x.open("popular-dark").tick()
	if n, _, dark, ok := x.offered(); !ok || n != 0 || dark != "FAKE-1" {
		t.Error("the first one is in Rex already: ", n, dark, ok)
	}
}

// The Enter that chose HexRex in the palette may still be held down.
func TestHeldEnterFromThePalette(t *testing.T) {
	x := newList(t)
	for range 5 {
		x.rexEnterOnly()
	}
	last := x.timers[len(x.timers)-1:]
	x.timers = x.timers[:len(x.timers)-1]
	x.tick()
	if _, _, _, ok := x.offered(); ok {
		t.Fatal("an old timer ended the wait")
	}
	x.timers = last
	x.tick()
	if _, _, _, ok := x.offered(); !ok {
		t.Error("not offered after the wait")
	}
}

func (x *saver) rexEnterOnly() {
	x.t.Helper()
	if _, _, _, ok := x.offered(); ok {
		x.t.Fatal("offered during a held Enter")
	}
	x.keys("enter")
}

func TestOfferMatchesTheList(t *testing.T) {
	x := newList(t)
	x.tick()
	none := func(what string) {
		t.Helper()
		if _, _, _, ok := x.offered(); ok {
			t.Error("still on offer: " + what)
		}
	}
	x.keys("down")
	none("after moving")
	x.keys("enter").sees("Press Enter again to use Cinder.")
	x.tick()
	if q := x.quick; !q.waiting || q.theme.ID != "cinder" {
		t.Errorf("offer: %v %s", q.waiting, q.theme.ID)
	}
	x.keys("?")
	none("in help")
	x.keys("esc").tick()
	x.keys("s")
	none("before the menu is ready")
	x.keys("esc").tick()
	x.send(resize(20, 5))
	none("in a tiny pane")
	x.send(resize(80, 24))
	x.tick()
	x.keys("enter").sees(notPickedUp[:40])
	x.gate.closeWithin(time.Second)
	none("after a signal")
}

func TestEscGoesBack(t *testing.T) {
	x := newList(t)
	for _, c := range []struct {
		key  string
		back bool
	}{{"?", true}, {"esc", false}, {"s", true}, {"esc", false}, {"/", true}, {"a", true}, {"down", true}, {"esc", false}} {
		x.keys(c.key)
		if x.escGoesBack() != c.back {
			t.Errorf("after %s: %v", c.key, !c.back)
		}
	}
	x.keys("/")
	x.gate.closeWithin(time.Second)
	if x.escGoesBack() {
		t.Error("left behind after quitting")
	}
}

func TestSavingFromSearch(t *testing.T) {
	x := newList(t)
	x.open("all").keys("/").typeText("grove").tick().rexEnter(false)
	x.sees("Using Grove.")
	x.want("the search is over", x.query+x.tab()+" "+x.current.ID, "all grove")
	x.keys("esc")
	if !x.quitting {
		t.Error("one Esc should leave")
	}
}

func TestQuickEscRightAfterEnter(t *testing.T) {
	x := newList(t)
	x.tick()
	os.Remove(x.file()) // Rex took it, and HexRex hasn't noticed
	x.keys("esc")
	x.want("recent", recents(x), "aurora-night")
	x = newList(t)
	x.tick().keys("esc")
	x.want("nothing was saved", recents(x), "")
}

func TestMovingOnWhileSaving(t *testing.T) {
	x := newList(t)
	x.tick()
	night := x.current
	os.Remove(x.file())
	x.quick.working, x.quick.on, x.quick.waiting = true, false, false
	x.keys("down")
	x.send(quickResultMsg{t: night, step: save.Request{WantDark: &night}, res: save.Result{Status: save.Done}})
	x.want("the newer preview comes back", x.fake.calls(), "show cinder, restore, show cinder")
	x.sees("Using Aurora Night.")
}

func TestQuickSaveFails(t *testing.T) {
	result := func(r quickResultMsg) *saver {
		x := newList(t)
		x.tick()
		x.quick.working, x.quick.on, x.quick.waiting = true, false, false
		r.t = x.current
		x.send(r)
		return x
	}
	result(quickResultMsg{err: rex.ErrRemoteControlOff}).sees("Open it from Rex's command palette")
	result(quickResultMsg{res: save.Result{Status: save.Failed}}).sees("That didn't work. Your themes haven't changed.")
	x := result(quickResultMsg{res: save.Result{Status: save.NeedsStep, Next: &save.Request{WantDark: &theme.Theme{}}}})
	x.sees("Press Enter again to use it as your dark theme.")
}

func TestSavedNote(t *testing.T) {
	day := made("day", "Day", true, 0)
	step := save.Request{WantLight: &day, Scheme: "light", OldScheme: "dark"}
	for visible, want := range map[string]string{"light": "Using Day.", "": "Using Day.", "dark": "Saved Day, but Rex isn't in light mode yet."} {
		if got := savedNote(day, step, true, save.State{Settings: rex.Settings{Visible: visible}}); got != want {
			t.Errorf("%q: %s", visible, got)
		}
	}
}

// Renewing an offer reads Rex's settings again. The old offer has to be gone
// by then, or Rex could take it unnoticed.
func TestRenewingWithdrawsFirst(t *testing.T) {
	x := newList(t)
	x.tick()
	x.quick.offered = time.Now().Add(-2 * refreshAfter)
	_, renew := x.Update(quickWatchMsg{x.quick.seq})
	if _, _, _, ok := x.offered(); ok {
		t.Error("still on offer")
	}
	x.run(renew)
	if _, _, _, ok := x.offered(); !ok {
		t.Error("not offered again")
	}
}

func TestTakenWhileMovingOn(t *testing.T) {
	x := newList(t)
	x.tick()
	os.Remove(x.file())
	if !x.quickWithdraw() {
		t.Error("the save went unnoticed")
	}
	if x.quickWithdraw() {
		t.Error("nothing is on offer now")
	}
}

// Checking a save can take seconds, and any key clears the line that says so.
func TestKeysWhileSaving(t *testing.T) {
	x := newList(t)
	x.tick()
	os.Remove(x.file())
	x.Update(quickWatchMsg{x.quick.seq}) // Rex took it, and the check isn't done
	x.keys("enter").sees("Saving…")      // still held down
	for _, k := range []string{"s", "enter"} {
		x.keys("down", k).sees("Still saving Aurora Night. Try again in a moment.")
		if x.overlay != nil {
			t.Error("a second save could mix with the first")
		}
	}
}

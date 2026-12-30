package ui

import (
	"context"
	"encoding/json"
	"errors"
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

type saver struct {
	*harness
	rex    *rextest.Fake
	timers []tea.Msg
}

func newSaver(t *testing.T, change ...func(*Deps)) *saver {
	t.Helper()
	x := &saver{rex: &rextest.Fake{Light: "old-light", Dark: "old-dark", Fail: map[string]error{}}}
	x.harness = newHarness(t, append([]func(*Deps){func(d *Deps) { d.Rex, d.BlockID, d.Loaded = x.rex, "block:own", true }}, change...)...)
	x.after = func(_ time.Duration, msg tea.Msg) tea.Cmd { x.timers = append(x.timers, msg); return nil }
	return x
}

func (x *saver) keys(keys ...string) *saver { x.t.Helper(); x.harness.keys(keys...); return x }

func (x *saver) open(id string) *saver { x.t.Helper(); x.harness.open(id); x.send(nil); return x }

func (x *saver) typeText(s string) *saver { x.t.Helper(); x.harness.typeText(s); return x }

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
		Scheme      string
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
		if p.Scheme != "" {
			x.rex.SetScheme(ctx, p.Scheme)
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

func TestSetAsCurrent(t *testing.T) {
	x := newSaver(t)
	x.keys("down", "down", "up", "up", "s")
	x.sees("> Set as current theme")
	x.sees("Set as light theme")
	x.sees("Set as dark theme")
	if _, _, _, ok := x.offered(); ok {
		t.Error("offered before the wait was over")
	}
	x.tick().sees("Press Enter to save.")
	calls := x.fake.calls()
	x.rexEnter(false)
	x.slots("old-light", "FAKE-1")
	x.sees("Using Aurora Night.")
	x.want("Rex still follows macOS", x.rex.Scheme, "")
	x.want("the panes are reset once, after the save", x.fake.calls(), calls+", restore")
	x.want("recent", recents(x), "aurora-night")
	if x.overlay != nil || x.showing {
		t.Error("the menu should close by itself, with the original colors showing")
	}
}

func TestHeldEnterDoesNotSave(t *testing.T) {
	x := newSaver(t)
	x.keys("s")
	for range 5 {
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
	x.tick()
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
	x.keys("s")
	x.tick()
	check := func(what string, imports int, light, dark string) {
		t.Helper()
		n, l, d, ok := x.offered()
		if !ok || n != imports || l != light || d != dark {
			t.Errorf("%s: %d %q %q %v", what, n, l, d, ok)
		}
	}
	check("current", 1, "", "")
	x.keys("down")
	check("light", 1, "", "old-dark")
	x.keys("down")
	check("dark", 1, "", "")
	x.keys("down", "up")
	check("light again", 1, "", "old-dark")
	x.keys("up", "up")
	check("current again", 1, "", "")
	info, _ := os.Stat(x.file())
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
	x.keys("esc")
	if _, _, _, ok := x.offered(); ok || x.overlay != nil {
		t.Error("Esc should withdraw the offer and close")
	}
	x.tick()
	x.keys("s", "ctrl+c")
	if _, err := os.Stat(x.file()); err == nil {
		t.Error("quitting should withdraw the offer")
	}
}

func TestQuittingWithdraws(t *testing.T) {
	x := newSaver(t)
	x.keys("s")
	x.tick()
	x.gate.closeWithin(time.Second)
	if _, _, _, ok := x.offered(); ok {
		t.Error("still on offer")
	}
	x.keys("down")
	if _, _, _, ok := x.offered(); ok {
		t.Error("offered again after quitting began")
	}
}

func TestEveryChoice(t *testing.T) {
	for down, c := range []struct{ scheme, says string }{
		{"light", "Using Aurora Day. Rex now stays in light mode."},
		{"", "Aurora Day is now your light theme. Rex is in dark mode."},
		{"", "Aurora Day is now your dark theme."},
	} {
		x := newSaver(t)
		x.open("popular-light").keys("s")
		for range down {
			x.keys("down")
		}
		x.tick().rexEnter(false)
		if down == 2 {
			x.tick().rexEnter(false)
		}
		x.want("scheme", x.rex.Scheme, c.scheme)
		x.sees(c.says)
	}
}

func TestSecondStep(t *testing.T) {
	x := newSaver(t)
	x.keys("s", "down")
	x.tick().rexEnter(false)
	x.sees("Added to Rex. Press Enter again to use it as your light theme.")
	x.slots("old-light", "old-dark")
	if x.fake.calls() != "" || recents(x) != "" {
		t.Error("nothing is saved yet")
	}
	x.keys("enter")
	x.slots("old-light", "old-dark")
	x.tick().rexEnter(false)
	x.slots("FAKE-1", "old-dark")
	x.sees("Aurora Night is now your light theme.")

	x = newSaver(t)
	x.keys("s", "down")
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
	x.keys("s")
	x.sees("already in Rex")
	x.tick()
	x.rex.Light = "surprise"
	x.rexEnter(true)
	x.sees("Added to Rex. Press Enter again")
	x.tick().rexEnter(true)
	x.sees("That didn't work. Press Enter to put your themes back.")
	x.tick()
	x.keys("enter")
	x.sees(notPickedUp[:40])
	x.rexEnter(false)
	x.slots("old-light", "old-dark")
	x.sees("Your themes are back to what they were.")
	x.want("recent", recents(x), "")
}

func TestUnclearResults(t *testing.T) {
	result := func(res save.Result, err error) *saver {
		x := newSaver(t)
		x.keys("s")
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
	x.rex.NoSlots = true
	x.keys("s")
	x.sees("> Set as current theme")
	x.sees("Set as dark theme")
	x.sees("one choice is missing")
	if strings.Contains(plain(x.screen()), "Set as light theme") {
		t.Error("the light slot couldn't be put back")
	}
}

func TestStartedByHand(t *testing.T) {
	byHand := func(d *Deps) { d.Loaded = false }
	x := newSaver(t, byHand)
	x.keys("enter")
	x.slots("old-light", "FAKE-1")
	x.sees("Using Aurora Night.")
	x.keys("enter").sees("already your current theme")
	x.keys("down", "enter").sees("Using Cinder.")
	if _, _, _, ok := x.offered(); ok {
		t.Error("nobody would read the file")
	}

	x = newSaver(t, byHand)
	x.keys("s", "down")
	x.tick()
	x.keys("enter")
	x.slots("FAKE-1", "old-dark")
	x.sees("Aurora Night is now your light theme.")

	x = newSaver(t, byHand)
	x.rex.RemoteOff = true
	x.keys("enter").sees("Open it from Rex's command palette")
	x.want("no reset", x.fake.calls(), "")

	x = newSaver(t, byHand, func(d *Deps) { d.Rex = nil })
	x.keys("enter").sees("Couldn't save: the rex program wasn't found")
}

func TestSaveMenuFits(t *testing.T) {
	x := newSaver(t)
	x.open("popular-light").keys("s")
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
}

func TestSaveSnapshots(t *testing.T) {
	x := newSaver(t)
	x.send(resize(80, 24))
	x.keys("s")
	x.tick()
	snapshot(t, x.harness, "save-menu")
	x.rexEnter(false)
	snapshot(t, x.harness, "save-done")
	x = newSaver(t)
	x.send(resize(50, 12))
	x.open("popular-light").keys("s")
	x.tick().rexEnter(false)
	snapshot(t, x.harness, "save-switched")
}

// Rex can take the offer after HexRex last looked, while it's withdrawing it.
func TestTakenWhileWithdrawing(t *testing.T) {
	for name, act := range map[string]func(*saveMenu){
		"closing":     func(s *saveMenu) { s.close() },
		"a new offer": func(s *saveMenu) { s.offer() },
	} {
		x := newSaver(t)
		x.keys("s").tick()
		os.Remove(x.file())
		s := x.overlay.(*saveMenu)
		act(s)
		if _, _, _, ok := x.offered(); ok || s.stage != saveWorking {
			t.Errorf("%s: the save went unnoticed: stage %d, offered again: %v", name, s.stage, ok)
		}
	}
}

func TestQuitRightAfterSave(t *testing.T) {
	take := func(x *saver) { os.Remove(x.file()) }
	for name, c := range map[string]struct {
		keys []string
		do   func(*saver)
		want string
	}{
		"not taken": {[]string{"s"}, func(*saver) {}, ""},
		"unnoticed": {[]string{"s"}, take, "aurora-night"},
		"checking": {[]string{"s"}, func(x *saver) {
			take(x)
			x.Update(saveWatchMsg{x.overlay.(*saveMenu), x.overlay.(*saveMenu).seq})
		}, "aurora-night"},
		"first of two steps": {[]string{"s", "down"}, take, ""},
		"second step":        {[]string{"s", "down"}, func(x *saver) { x.rexEnter(false).tick(); take(x) }, "aurora-night"},
		"putting back": {[]string{"s"}, func(x *saver) {
			s := x.overlay.(*saveMenu)
			s.step.WantLight, s.step.WantDark = nil, nil
			take(x)
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			x := newSaver(t)
			x.keys(c.keys...).tick()
			c.do(x)
			x.keys("ctrl+c")
			x.want("recent", recents(x), c.want)
		})
	}
}

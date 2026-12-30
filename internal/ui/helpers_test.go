package ui

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/store"
	"github.com/d-daemon/hexrex/internal/theme"
)

// fakePreview records what a preview session would do.
type fakePreview struct {
	mu      sync.Mutex
	log     []string // "show ID" and "restore"
	skipped int
	hold    chan struct{} // Restore waits for this, if set
	err     error
	ctxErr  error // the state of the context Restore got
}

func (f *fakePreview) Show(t theme.Theme) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, "show "+t.ID)
}

func (f *fakePreview) Restore(ctx context.Context) error {
	f.mu.Lock()
	hold := f.hold
	f.ctxErr = ctx.Err()
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, "restore")
	return f.err
}

func (f *fakePreview) Skipped() int { f.mu.Lock(); defer f.mu.Unlock(); return f.skipped }

func (f *fakePreview) calls() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.log, ", ")
}

func gray(v uint8) theme.RGB { return theme.RGB{R: v, G: v, B: v} }

// made returns an invented theme with readable colors.
func made(id, name string, light bool, rank int) theme.Theme {
	t := theme.Theme{
		ID: id, Name: name, Light: light, Rank: rank, Background: gray(16), Foreground: gray(240), Cursor: gray(200),
		License: "MIT", Author: "Author of " + name, SourceURL: "https://example.com/" + id,
	}
	for i := range t.ANSI {
		t.ANSI[i] = theme.RGB{R: 200, G: uint8(120 + 8*i), B: 160}
	}
	if light {
		t.Background, t.Foreground = gray(250), gray(16)
		for i := range t.ANSI {
			t.ANSI[i] = theme.RGB{R: 40, G: uint8(5 * i), B: 120}
		}
	}
	return t
}

func testThemes() []theme.Theme {
	night, day := made("aurora-night", "Aurora Night", false, 1), made("aurora-day", "Aurora Day", true, 2)
	night.PairID, day.PairID = day.ID, night.ID
	faint := made("faint", "Faint", false, 0)
	faint.Foreground = gray(90)
	long := made("long", "A Theme With A Remarkably Long Name That Goes On And On Without End", false, 0)
	twinA, twinB := made("twin", "Twin", false, 0), made("twin-2", "Twin", false, 0)
	twinA.Author, twinB.Author = "Ann", "Bo"
	return []theme.Theme{
		night, day, made("birch", "Birch", true, 3), made("cinder", "Cinder", false, 4), made("dune", "Dune", true, 0),
		made("east", "East", false, 5), faint, made("grove", "Grove", false, 0), made("harbor", "Harbor", true, 0), long, twinA, twinB,
	}
}

type harness struct {
	*model
	t    *testing.T
	fake *fakePreview
	st   *store.Store
}

func newHarness(t *testing.T, change ...func(*Deps)) *harness {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, fake: &fakePreview{}, st: st}
	d := Deps{Catalog: catalog.New(catalog.File{Themes: testThemes()}), Store: st, Preview: h.fake}
	for _, c := range change {
		c(&d)
	}
	h.model = newModel(d, &gate{p: d.Preview})
	h.after = func(time.Duration, tea.Msg) tea.Cmd { return nil } // tests send skippedMsg themselves
	h.send(tea.WindowSizeMsg{Width: 120, Height: 35})
	return h
}

// send delivers a message and runs the commands that follow.
func (h *harness) send(msg tea.Msg) {
	h.t.Helper()
	_, cmd := h.Update(msg)
	h.run(cmd)
}

func (h *harness) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			h.run(c)
		}
	default:
		h.send(msg)
	}
}

var named = map[string]rune{
	"left": tea.KeyLeft, "right": tea.KeyRight, "up": tea.KeyUp, "down": tea.KeyDown, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "home": tea.KeyHome, "end": tea.KeyEnd,
	"tab": tea.KeyTab, "enter": tea.KeyEnter, "esc": tea.KeyEscape, "backspace": tea.KeyBackspace, "space": tea.KeySpace,
}

func press(k string) tea.KeyPressMsg {
	switch k {
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	if c, ok := named[k]; ok {
		return tea.KeyPressMsg{Code: c}
	}
	return tea.KeyPressMsg{Code: []rune(k)[0], Text: k}
}

func (h *harness) keys(keys ...string) *harness {
	h.t.Helper()
	for _, k := range keys {
		h.send(press(k))
	}
	return h
}

func (h *harness) typeText(s string) *harness {
	h.t.Helper()
	for _, r := range s {
		if r == ' ' {
			h.keys("space")
		} else {
			h.keys(string(r))
		}
	}
	return h
}

// open goes to a tab by its ID.
func (h *harness) open(id string) *harness {
	h.t.Helper()
	for i, t := range h.tabs {
		if t.ID == id {
			h.run(h.openTab(i))
			return h
		}
	}
	h.t.Fatal("no tab ", id)
	return h
}

func (h *harness) count(id string) int {
	for i, t := range h.tabs {
		if t.ID == id {
			return h.counts[i]
		}
	}
	return -1
}

func (h *harness) tab() string { return h.tabs[h.active].ID }

func (h *harness) want(what, got, want string) {
	h.t.Helper()
	if got != want {
		h.t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

// refresh reads the lists again, like after a download.
func (h *harness) refresh() {
	h.t.Helper()
	h.reload()
	h.run(h.find(h.current.ID, 0))
}

func plain(s string) string { return ansi.Strip(s) }

func (h *harness) screen() string { return h.View().Content }

func (h *harness) sees(text string) {
	h.t.Helper()
	if !strings.Contains(plain(h.screen()), text) {
		h.t.Errorf("the screen lacks %q:\n%s", text, plain(h.screen()))
	}
}

func (h *harness) listed() string {
	var out []string
	for _, t := range h.themes {
		out = append(out, t.ID)
	}
	return strings.Join(out, " ")
}

func (h *harness) favorite(ids ...string) {
	h.t.Helper()
	for _, id := range ids {
		th, ok := h.deps.Catalog.ByID(id)
		if !ok {
			h.t.Fatal(fmt.Sprint("no theme ", id))
		}
		if _, err := h.st.ToggleFavorite(th); err != nil {
			h.t.Fatal(err)
		}
	}
}

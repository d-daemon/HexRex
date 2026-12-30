package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func resize(w, h int) tea.WindowSizeMsg { return tea.WindowSizeMsg{Width: w, Height: h} }

func checkFits(t *testing.T, h *harness, w, ht int) {
	t.Helper()
	lines := strings.Split(h.screen(), "\n")
	if len(lines) > ht {
		t.Errorf("%d by %d: %d lines", w, ht, len(lines))
	}
	for i, l := range lines {
		if n := width(l); n > w {
			t.Errorf("%d by %d: line %d is %d wide: %q", w, ht, i, n, plain(l))
		}
	}
}

func TestLayoutLimits(t *testing.T) {
	h := newHarness(t)
	for _, tc := range []struct {
		w, h int
		kind layoutKind
	}{{90, 12, wide}, {89, 12, narrow}, {50, 12, narrow}, {49, 12, tooSmall}, {50, 11, tooSmall}, {120, 11, tooSmall}} {
		h.send(resize(tc.w, tc.h))
		if got := h.layout().kind; got != tc.kind {
			t.Errorf("%d by %d: layout %v, want %v", tc.w, tc.h, got, tc.kind)
		}
	}
	h.send(resize(80, 18))
	if d := h.layout().details; d != 5 {
		t.Errorf("%d lines of details at 18 rows", d)
	}
	h.send(resize(80, 17))
	if d := h.layout().details; d != 2 {
		t.Errorf("%d lines of details at 17 rows", d)
	}
	h.send(resize(49, 12))
	h.sees("HexRex needs at least 50 by 12.")
	h.sees("This pane is 49\nby 12.")
}

func TestEverySizeFits(t *testing.T) {
	plainOne, busy, search, help := newHarness(t), newHarness(t), newHarness(t), newHarness(t)
	busy.open("all").keys("f", "down", "c")
	busy.send(noteMsg("A note that is rather long, so that it has to be cut in a window that isn't wide enough for all of it"))
	search.keys("/").typeText(strings.Repeat("long query ", 6))
	help.keys("?")
	for i, h := range []*harness{plainOne, busy, search, help} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			for w := 1; w <= 130; w++ {
				for ht := 1; ht <= 45; ht++ {
					h.Update(resize(w, ht))
					checkFits(t, h, w, ht)
				}
				if t.Failed() {
					return
				}
			}
		})
	}
}

func TestResizeKeepsEverything(t *testing.T) {
	h := newHarness(t)
	h.keys("/").typeText("a")
	h.keys("down", "down")
	before := h.tab() + h.query + h.current.ID
	for _, s := range [][2]int{{55, 13}, {20, 5}, {1, 1}, {120, 35}} {
		h.send(resize(s[0], s[1]))
	}
	h.want("after resizing", h.tab()+h.query+h.current.ID, before)
}

func TestTabRow(t *testing.T) {
	h := newHarness(t)
	h.send(resize(70, 20))
	h.sees(" Popular Dark 3 ")
	h.send(resize(52, 20))
	first := func() string { return strings.Split(plain(h.screen()), "\n")[0] }
	if l := first(); !strings.Contains(l, "Popular Dark 3") || strings.Contains(l, "All 12") {
		t.Errorf("only the active tab should have a count: %q", l)
	}
	h.tabs = append(h.tabs, tab{ID: "x", Title: "A Tab With Quite A Long Title", Themes: h.tabs[0].Themes})
	h.counts = append(h.counts, 3)
	if l := first(); !strings.Contains(l, "›") || !strings.Contains(l, "Popular Dark 3") {
		t.Errorf("cut on the right: %q", l)
	}
	h.keys("shift+tab")
	if l := first(); !strings.Contains(l, "‹") || !strings.Contains(l, "Long Title 3") {
		t.Errorf("cut on the left: %q", l)
	}
}

func TestHintsKeepEsc(t *testing.T) {
	h := newHarness(t)
	h.keys("down")
	for _, w := range []int{120, 70, 50} {
		h.send(resize(w, 20))
		h.sees("Esc")
	}
	if s := plain(h.screen()); strings.Contains(s, "? help") {
		t.Error("the hints weren't shortened")
	}
}

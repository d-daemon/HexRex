package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/d-daemon/hexrex/internal/catalog"
)

func TestSearchKeepsTheHighlight(t *testing.T) {
	h := newHarness(t)
	h.open("all").keys("home", "down") // Aurora Night
	h.want("start", h.current.ID, "aurora-night")
	calls := h.fake.calls()
	h.keys("/").typeText("aur")
	h.want("results", h.listed(), "aurora-night aurora-day")
	h.want("kept", h.current.ID, "aurora-night")
	h.want("no new preview", h.fake.calls(), calls)
	h.typeText("ora d")
	h.want("the first result", h.current.ID, "aurora-day")
	h.want("previewed", h.fake.calls(), calls+", show aurora-day")
	h.sees("Search: aurora d")
	h.keys("esc")
	h.want("after clearing", h.current.ID+" "+h.query, "aurora-day ")
	if len(h.themes) != 12 || h.themes[h.cur].ID != "aurora-day" {
		t.Error("the highlight is on the wrong row")
	}
}

func TestSearchWithoutMatches(t *testing.T) {
	h := newHarness(t)
	h.keys("down")
	calls := h.fake.calls()
	h.keys("/").typeText("xyz")
	h.sees(`No themes match "xyz". Press Esc to clear.`)
	h.want("preview", h.fake.calls(), calls)
	h.sees("Popular Dark 0")
	h.keys("esc")
	h.want("highlight", h.current.ID, "cinder")
	h.want("preview after clearing", h.fake.calls(), calls)
}

func TestTypingIsText(t *testing.T) {
	h := newHarness(t)
	h.keys("/").typeText("jkfpc?/")
	h.want("query", h.query, "jkfpc?/")
	if h.overlay != nil || len(h.st.Favorites()) != 0 {
		t.Error("a letter worked as a command")
	}
	h.keys("backspace", "backspace")
	h.want("after backspace", h.query, "jkfpc")
	for range 9 {
		h.keys("backspace")
	}
	h.want("empty", h.query, "")
	h.open("all").typeText("aurora")
	h.keys("down", "j", "j", "k")
	h.want("an arrow stops typing", h.query+" "+h.current.ID, "aurora aurora-night")
	h.keys("/").typeText(" d")
	h.want("typing again", h.query+" "+h.listed(), "aurora d aurora-day")
}

func TestSearchCountsAndTabs(t *testing.T) {
	h := newHarness(t)
	h.keys("/").typeText("aurora")
	h.sees(" Popular Dark 1   Popular Light 1   All 2   Light 1   Dark 1   Favorites 0   Recent 0")
	h.keys("tab")
	h.want("the search goes along", h.tab()+": "+h.listed(), "popular-light: aurora-day")
}

func TestPaste(t *testing.T) {
	h := newHarness(t)
	h.send(tea.PasteMsg{Content: "ignored"})
	h.want("paste while browsing", h.query, "")
	h.keys("/")
	h.send(tea.PasteMsg{Content: "au\x1b[31mro\r\n\u202era"})
	h.want("cleaned", h.query, "au[31mrora")
	h.send(tea.PasteMsg{Content: strings.Repeat("é", 100)})
	if n := len([]rune(h.query)); n != 64 {
		t.Errorf("%d characters", n)
	}
	h.typeText("x")
	if n := len([]rune(h.query)); n != 64 {
		t.Errorf("%d characters after typing", n)
	}
}

func TestStoredTabsSearchLikeTheCatalog(t *testing.T) {
	h := newHarness(t)
	for _, th := range h.deps.Catalog.All() {
		h.favorite(th.ID)
	}
	for _, q := range []string{"aurora", "twin", "ann", "author", "e", "night aurora"} {
		seen := map[string]bool{}
		for _, th := range h.tabs[5].Themes(q) {
			seen[th.ID] = true
		}
		want := h.deps.Catalog.Search(q, catalog.Filter{})
		if len(seen) != len(want) {
			t.Errorf("%q: %d favorites, %d in the catalog", q, len(seen), len(want))
		}
		for _, th := range want {
			if !seen[th.ID] {
				t.Errorf("%q: favorites lack %s", q, th.ID)
			}
		}
	}
}

// Moving to All would mix dark and light themes, which is hard on the eyes.
func TestSearchStaysInTheList(t *testing.T) {
	for name, start := range map[string]func(*harness){
		"key":   func(h *harness) { h.keys("/") },
		"click": func(h *harness) { h.send(click(12, 1)) },
	} {
		h := newHarness(t)
		h.keys("down")
		h.sees("Search: press / and type a name")
		calls := h.fake.calls()
		start(h)
		h.want(name+" changes nothing yet", h.tab()+" "+h.current.ID+h.fake.calls(), "popular-dark cinder"+calls)
		h.typeText("aur")
		h.want("only this list", h.tab()+": "+h.listed(), "popular-dark: aurora-night")
		h.keys("right")
		h.want("the next list", h.tab()+": "+h.listed(), "popular-light: aurora-day")
		h.typeText("ora n")
		h.want("typing continues there", h.query+": "+h.listed(), "aurora n: ")
		h.send(resize(80, 24))
		h.sees(`No match for "aurora n" in this list. Press ← or → to search the others.`)
		h.keys("left")
		h.want("and back", h.tab()+": "+h.listed(), "popular-dark: aurora-night")
	}
	h := newHarness(t)
	h.open("light").keys("/").typeText("dune")
	if c := h.View().Cursor; c == nil || c.Position.X != len(" Search: dune") || c.Position.Y != 1 {
		t.Errorf("cursor: %+v", c)
	}
}

func TestSearchResultsDontFlash(t *testing.T) {
	h := newHarness(t)
	for _, th := range h.deps.Catalog.All() {
		h.favorite(th.ID)
		h.st.AddRecent(th)
	}
	for _, id := range []string{"all", "favorites", "recent"} {
		for _, q := range []string{"", "a", "author"} {
			h.open(id)
			h.run(h.search(q))
			changes := 0
			for i := 1; i < len(h.themes); i++ {
				if h.themes[i].Light != h.themes[i-1].Light {
					changes++
				}
			}
			if changes != 1 {
				t.Errorf("%s, %q: %d changes between dark and light", id, q, changes)
			}
		}
	}
}

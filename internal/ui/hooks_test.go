package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/d-daemon/hexrex/internal/theme"
)

type testOverlay struct{ got *[]string }

func (o testOverlay) Update(msg tea.Msg) (overlay, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		*o.got = append(*o.got, k.String())
		if k.String() == "x" {
			return o, func() tea.Msg { return closeOverlayMsg{Note: "Done.", Original: true} }
		}
	}
	return o, nil
}

func (o testOverlay) View(w, h int) string {
	return fmt.Sprintf("overlay %d by %d\n%s", w, h, strings.Repeat("too wide and too tall\n", 100))
}

func TestOverlay(t *testing.T) {
	h := newHarness(t)
	h.keys("/").typeText("a")
	h.keys("down")
	before, calls := h.tab()+h.query+h.current.ID, h.fake.calls()
	var got []string
	h.overlay = testOverlay{&got}
	h.keys("enter", "esc", "down", "tab", "/")
	h.want("keys", strings.Join(got, " "), "enter esc down tab /")
	h.sees("overlay ")
	checkFits(t, h, 120, 35)
	h.send(resize(50, 12))
	checkFits(t, h, 50, 12)
	h.keys("x")
	h.want("after closing", h.tab()+h.query+h.current.ID, before)
	h.want("no preview meanwhile", h.fake.calls(), calls)
	h.sees("Done.")
	if h.showing {
		t.Error("the panes were reset, so the original colors are showing")
	}
	h.keys("down")
	if h.fake.calls() == calls {
		t.Error("the next move should preview again")
	}
}

func TestActionRow(t *testing.T) {
	opened := 0
	h := newHarness(t)
	h.tabs[2].Extra = func(q string) []actionRow {
		return []actionRow{{Label: "Download more themes", Open: func() overlay { opened++; return testOverlay{new([]string)} }}}
	}
	h.open("all").keys("end")
	h.sees("> Download more themes")
	calls := h.fake.calls()
	h.want("counts leave it out", fmt.Sprint(h.count("all")), "12")
	h.keys("f", "enter", "s")
	h.want("no preview", h.fake.calls(), calls)
	if opened != 1 || h.overlay == nil || len(h.st.Favorites()) != 0 {
		t.Errorf("opened %d times", opened)
	}
	h.overlay = nil
	h.keys("up")
	if h.current.ID != h.themes[11].ID {
		t.Error("moving up should reach the last theme")
	}
	h.keys("/").typeText("zzz")
	h.sees("> Download more themes") // still offered when nothing matches
	h.keys("enter")
	if opened != 2 {
		t.Error("the row can't be opened in an empty search")
	}
}

func TestSeventhTab(t *testing.T) {
	h := newHarness(t)
	mine := made("mine-1", "Homemade", false, 0)
	h.tabs = append(h.tabs, tab{ID: "mine", Title: "Mine", Themes: func(q string) []theme.Theme {
		if q != "" && !strings.Contains("homemade", q) {
			return nil
		}
		return []theme.Theme{mine}
	}})
	h.send(catalogChangedMsg{})
	h.keys("shift+tab")
	h.want("tab", h.tab()+" "+h.current.ID, "mine mine-1")
	h.sees("Mine 1")
	h.keys("/").typeText("zz")
	h.sees("Mine 0")
	checkFits(t, h, 120, 35)
}

func TestCatalogChanged(t *testing.T) {
	h := newHarness(t)
	h.open("all").keys("down")
	extra := made("aaa", "Aaa", false, 0)
	extra.Origin = "downloaded"
	h.deps.Catalog.Add([]theme.Theme{extra})
	calls := h.fake.calls()
	h.send(catalogChangedMsg{})
	h.want("highlight", h.current.ID+" "+h.themes[h.cur].ID, "aurora-night aurora-night")
	h.want("no new preview", h.fake.calls(), calls)
	if h.count("all") != 13 {
		t.Errorf("All has %d", h.count("all"))
	}
}

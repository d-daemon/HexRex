package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/d-daemon/hexrex/internal/theme"
)

func TestTabsAndCounts(t *testing.T) {
	h := newHarness(t)
	h.favorite("east", "birch")
	h.st.AddRecent(testThemes()[0])
	h.send(catalogChangedMsg{})
	var got []string
	for i, tb := range h.tabs {
		got = append(got, fmt.Sprint(tb.ID, " ", h.counts[i]))
	}
	h.want("tabs", strings.Join(got, ", "), "popular-dark 3, popular-light 2, all 12, light 4, dark 8, favorites 2, recent 1")
	h.sees(" Popular Dark 3   Popular Light 2   All 12   Light 4   Dark 8   Favorites 2   Recent 1")
}

func TestTabKeysWrapAndRemember(t *testing.T) {
	h := newHarness(t)
	h.keys("down", "down")
	h.want("highlight", h.current.ID, "east")
	h.keys("shift+tab")
	h.want("before the first tab", h.tab(), "recent")
	h.keys("tab", "tab", "tab")
	h.want("tab", h.tab(), "all")
	h.want("first theme in a new tab", h.current.ID, "long")
	h.keys("down", "shift+tab", "shift+tab")
	h.want("Popular Dark remembers", h.current.ID, "east")
	h.keys("tab", "tab")
	h.want("All remembers", h.current.ID, "aurora-night")
}

func TestArrowsChangeTheList(t *testing.T) {
	h := newHarness(t)
	h.keys("right")
	h.want("right", h.tab(), "popular-light")
	h.keys("left", "left")
	h.want("left goes around too", h.tab(), "recent")
	h.keys("up", "down") // an empty list
	h.keys("right", "up")
	h.want("up at the top", h.current.ID, "east")
	h.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	h.want("the wheel stops at the end", h.current.ID, "east")
}

// Every step between a dark and a light theme flashes the whole tab.
func TestDarkAndLightAreApart(t *testing.T) {
	h := newHarness(t)
	h.want("popular dark", h.open("popular-dark").listed(), "aurora-night cinder east")
	h.want("popular light", h.open("popular-light").listed(), "aurora-day birch")
	changes := func(where string, want int) {
		t.Helper()
		n := 0
		for i := 1; i < len(h.themes); i++ {
			if h.themes[i].Light != h.themes[i-1].Light {
				n++
			}
		}
		if n != want {
			t.Errorf("%s: %d changes between dark and light", where, n)
		}
	}
	h.open("all")
	changes("All", 1)
	p, _ := newThemePicker(h.model, nil)
	h.themes = p.(*themePicker).themes
	changes("start from a theme: the popular ones, then the rest", 3)
}

func TestLastTab(t *testing.T) {
	for stored, want := range map[string]string{"dark": "dark", "no such tab": "popular-dark", "popular": "popular-dark", "": "popular-dark"} {
		h := newHarness(t, func(d *Deps) {
			if err := d.Store.SetLastTab(stored); err != nil {
				t.Fatal(err)
			}
		})
		h.want("opened "+stored, h.tab(), want)
	}
}

func TestFavoritesKeepTheirColors(t *testing.T) {
	old := testThemes()[3]
	old.Background = theme.RGB{R: 99}
	gone := made("gone", "Gone Upstream", false, 0)
	h := newHarness(t, func(d *Deps) {
		d.Store.ToggleFavorite(old)
		d.Store.ToggleFavorite(gone)
		d.Store.SetLastTab("favorites")
	})
	h.want("favorites", h.listed(), "gone cinder")
	h.keys("down")
	if h.current.Background.R != 99 {
		t.Error("a favorite took the catalog's colors")
	}
	h.open("popular-dark").keys("home", "down")
	h.want("the catalog's version", fmt.Sprint(h.current.ID, " ", h.current.Background.R), "cinder 16")
}

func TestToggleFavorite(t *testing.T) {
	h := newHarness(t)
	h.keys("f")
	if !strings.Contains(plain(h.screen()), "★") || h.count("favorites") != 1 {
		t.Error("the favorite isn't marked or counted")
	}
	h.keys("down", "f", "down", "f", "shift+tab", "shift+tab")
	h.want("newest first", h.tab()+": "+h.listed(), "favorites: east cinder aurora-night")
	h.keys("down", "f")
	h.want("after removing the middle one", h.current.ID, "aurora-night")
	h.keys("f")
	h.want("after removing the last one", h.current.ID, "east")
	h.keys("f")
	h.sees("No favorites yet. Press f on a theme to add one.")
	before := h.fake.calls()
	h.keys("f", "enter", "s", "c", "down", "up", "end")
	if len(h.st.Favorites()) != 0 {
		t.Error("f added a theme that isn't in the list")
	}
	h.want("nothing was previewed", h.fake.calls(), before)
}

func TestFavoriteThatCannotBeSaved(t *testing.T) {
	h := newHarness(t)
	os.MkdirAll(h.st.Dir()+"/state.json/x", 0o700)
	h.keys("f")
	h.sees("Couldn't save the favorite")
	if len(h.favorites) != 0 {
		t.Error("it's marked anyway")
	}
}

func TestMoving(t *testing.T) {
	h := newHarness(t)
	h.send(resize(60, 12)) // six rows
	h.open("all")
	at := func(k string, want int) {
		t.Helper()
		h.keys(k)
		if h.cur != want {
			t.Errorf("%s: row %d, want %d", k, h.cur, want)
		}
		if rows := h.layout().rows; h.cur < h.top || h.cur >= h.top+rows {
			t.Errorf("%s: row %d isn't among rows %d to %d", k, h.cur, h.top, h.top+rows-1)
		}
		h.sees("> ")
	}
	at("pgup", 0)
	at("j", 1)
	at("k", 0)
	at("pgdown", 6)
	at("pgdown", 11)
	at("pgdown", 11)
	at("pgup", 5)
	at("end", 11)
	at("up", 10)
	at("home", 0)
	at("up", 11) // around the ends
	at("down", 0)
	at("k", 11)
	at("j", 0)
}

func TestRowsAreSafe(t *testing.T) {
	bad := made("bad", "Evil\x1b[31m\nName\t"+strings.Repeat("漢字", 60), false, 1)
	bad.Author = "A\x1b]11;red\x07"
	h := newHarness(t, func(d *Deps) { d.Store.ToggleFavorite(bad); d.Store.SetLastTab("favorites") })
	for _, size := range [][2]int{{120, 35}, {60, 20}, {50, 12}} {
		h.send(resize(size[0], size[1]))
		checkFits(t, h, size[0], size[1])
		if s := h.screen(); strings.Contains(s, "\x1b[31m Name") || strings.Contains(s, "\x07") || strings.Contains(s, "\x1b]") {
			t.Errorf("control characters reached the screen: %q", s)
		}
	}
	h = newHarness(t)
	h.open("all")
	h.sees("Twin (Ann)")
	h.sees("Twin (Bo)")
	if strings.Contains(plain(h.screen()), "Birch (") {
		t.Error("a name that isn't repeated shows its author in the list")
	}
}

func TestMarks(t *testing.T) {
	h := newHarness(t)
	h.open("all")
	for _, l := range strings.Split(plain(h.screen()), "\n") {
		l = strings.Split(l+"││", "│")[1]
		for name, mark := range map[string]string{"Faint": "!", "Birch": "☼"} {
			if strings.Contains(l, name) != strings.Contains(l, mark) && strings.Contains(l, name) {
				t.Errorf("%q lacks %q", l, mark)
			}
		}
		if strings.Contains(l, "Cinder") && strings.ContainsAny(l, "!☼★") {
			t.Errorf("unexpected mark in %q", l)
		}
	}
}

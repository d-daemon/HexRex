package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestEscOrder(t *testing.T) {
	h := newHarness(t)
	h.keys("down", "/").typeText("aurora")
	h.keys("down", "?")
	if h.overlay == nil {
		t.Fatal("no help")
	}
	h.sees("Compare with the original")
	h.keys("esc")
	h.want("first Esc closes help", h.query, "aurora")
	h.keys("esc")
	if h.query != "" || h.quitting {
		t.Error("the second Esc should only clear the search")
	}
	h.keys("esc")
	if !h.quitting || !strings.HasSuffix(h.fake.calls(), "restore") {
		t.Error("the third Esc should restore and quit")
	}
	h = newHarness(t)
	h.keys("/", "esc")
	if h.quitting || h.typing {
		t.Error("Esc in an empty search should only end typing")
	}
}

func TestQuitReturnsQuit(t *testing.T) {
	for _, k := range []string{"esc", "ctrl+c"} {
		h := newHarness(t)
		if k == "ctrl+c" {
			h.keys("?") // Ctrl-C works from anywhere
		}
		_, cmd := h.Update(press(k))
		if _, ok := cmd().(tea.QuitMsg); !ok || h.fake.calls() != "restore" {
			t.Errorf("%s: %q", k, h.fake.calls())
		}
	}
}

func TestChoices(t *testing.T) {
	h := newHarness(t)
	h.keys("p")
	if h.overlay != nil {
		t.Error("p does nothing any more")
	}
	h.keys("s")
	h.sees("Set as current theme")
}

func click(x, y int) tea.MouseClickMsg { return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft} }

func TestMouse(t *testing.T) {
	for _, size := range [][2]int{{120, 35}, {70, 20}} {
		h := newHarness(t)
		h.send(resize(size[0], size[1]))
		find := func(text string) (int, int) {
			for y, l := range strings.Split(plain(h.screen()), "\n") {
				if i := strings.Index(l, text); i >= 0 {
					return width(l[:i]), y
				}
			}
			t.Fatalf("%q isn't on the screen", text)
			return 0, 0
		}
		h.send(click(find("Cinder")))
		h.want("click on a theme", h.current.ID, "cinder")
		x, y := find("All")
		h.send(click(x, y))
		h.want("click on a tab", h.tab(), "all")
		before := h.current.ID + h.tab()
		h.send(click(0, 2))
		h.send(click(size[0]-1, size[1]-1))
		h.send(click(5, size[1]-2))
		h.want("clicks elsewhere", h.current.ID+h.tab(), before)
		h.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
		h.want("wheel down", h.themes[1].ID, h.current.ID)
		h.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
		h.want("wheel up", h.themes[0].ID, h.current.ID)
	}
}

func TestSmallWindowKeys(t *testing.T) {
	h := newHarness(t)
	h.send(resize(30, 8))
	h.keys("down", "f", "/")
	h.want("other keys do nothing", h.fake.calls(), "")
	h.keys("esc")
	if !h.quitting {
		t.Error("Esc doesn't quit")
	}
}

func TestFirstRunHint(t *testing.T) {
	const hint = "Arrows to preview, Enter to use one, Esc to leave."
	h := newHarness(t)
	h.sees(hint)
	h.keys("down")
	if strings.Contains(plain(h.screen()), hint) {
		t.Error("the hint stays after a key press")
	}
	h = newHarness(t, func(d *Deps) { d.Store.SetLastTab("all") })
	if strings.Contains(plain(h.screen()), hint) {
		t.Error("the hint shows again")
	}
	h = newHarness(t, func(d *Deps) { d.Notice = "Something to know." })
	h.sees("Something to know.")
}

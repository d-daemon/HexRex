package ui

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
)

const maxQuery = 64

func (m *model) key(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	if m.layout().kind == tooSmall && k != "esc" {
		return nil
	}
	if m.typing {
		if text := msg.Key().Text; text != "" {
			return m.search(m.query + text)
		}
		if k == "backspace" {
			q := []rune(m.query)
			return m.search(string(q[:max(0, len(q)-1)]))
		}
	}
	rows := max(1, m.layout().rows)
	last := len(m.themes) + len(m.actions) - 1
	move := func(to int) tea.Cmd {
		m.typing = false
		return m.move(to)
	}
	switch k {
	case "esc":
		if m.typing || m.query != "" {
			m.typing = false
			return m.search("")
		}
		return m.quit()
	case "up", "k":
		if m.cur == 0 {
			return move(last)
		}
		return move(m.cur - 1)
	case "down", "j":
		if m.cur >= last {
			return move(0)
		}
		return move(m.cur + 1)
	case "pgup":
		return move(m.cur - rows)
	case "pgdown":
		return move(m.cur + rows)
	case "home":
		return move(0)
	case "end":
		return move(last)
	case "tab", "right":
		return m.openTab((m.active + 1) % len(m.tabs))
	case "shift+tab", "left":
		return m.openTab((m.active + len(m.tabs) - 1) % len(m.tabs))
	case "/":
		m.typing = true // in this list; Left and Right search the others
	case "f":
		return m.toggleFavorite()
	case "s":
		if e, own := m.own(); own && e.Draft && m.isOwnTab() {
			m.note = "This is a draft. Press Enter to open it, then s to save it."
			return nil
		}
		if t, ok := m.selected(); ok {
			if m.quick.working {
				m.note = m.stillSaving()
				return nil
			}
			var cmd tea.Cmd
			m.overlay, cmd = m.openSave(t)
			return cmd
		}
	case "c":
		return m.toggleCompare()
	case "n":
		if m.deps.Mine != nil {
			m.overlay = newStartMenu(m)
		}
	case "e":
		if t, ok := m.selected(); ok && m.deps.Mine != nil {
			return m.edit(t)
		}
	case "R", "d":
		if e, ok := m.own(); ok {
			m.overlay = m.renameBox(e)
			if k == "d" {
				m.overlay = m.deleteOwnBox(e)
			}
		}
	case "x":
		if e, ok := m.own(); ok {
			if s, saved := m.deps.Mine.Saved(e.ID); saved && !m.isOwnTab() {
				e = s // the other tabs show the saved version, not the draft
			}
			m.overlay = m.exportBox(e, nil)
			return nil
		}
		if t, ok := m.selected(); ok && m.deletable(t) {
			m.overlay = m.deleteBox(t)
		}
	case "?":
		m.overlay = help{}
	case "enter":
		if e, ok := m.own(); ok && e.Draft && m.isOwnTab() {
			return m.edit(e.Theme())
		}
		if t, ok := m.selected(); ok {
			return m.quickEnter(t)
		}
		if i := m.cur - len(m.themes); i < len(m.actions) {
			m.overlay = m.actions[i].Open()
		}
	}
	return nil
}

func (m *model) click(x, y int) tea.Cmd {
	l := m.layout()
	if l.kind == tooSmall {
		return nil
	}
	if y == 0 {
		_, spans := m.tabRow(m.winW)
		for _, s := range spans {
			if x >= s.from && x < s.to {
				return m.openTab(s.tab)
			}
		}
		return nil
	}
	if y == 1 {
		m.typing = true
		return nil
	}
	row := m.top + y - l.listY
	if x < l.listX || x >= l.listX+l.listW || y < l.listY || y >= l.listY+l.rows || row >= len(m.themes)+len(m.actions) {
		return nil
	}
	m.typing = false
	return m.move(row)
}

func cleanQuery(s string) string {
	r := []rune(strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, s))
	return string(r[:min(len(r), maxQuery)])
}

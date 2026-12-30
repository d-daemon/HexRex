package ui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/d-daemon/hexrex/internal/theme"
)

func (m *model) View() tea.View {
	v := tea.NewView(m.content())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	if m.typing && m.overlay == nil && m.layout().kind != tooSmall {
		v.Cursor = tea.NewCursor(width(searchLabel)+width(m.visibleQuery()), 1)
	}
	return v
}

func (m *model) content() string {
	w, h := m.winW, m.winH
	if w <= 0 || h <= 0 {
		return ""
	}
	l := m.layout()
	var lines []string
	switch {
	case l.kind == tooSmall:
		lines = wrap(fmt.Sprintf("HexRex needs at least %d by %d. This pane is %d by %d.", minWidth, minHeight, w, h), w)
	case m.overlay != nil:
		lines = clip(m.overlay.View(w, h-1), w, h-1)
		lines = append(lines, m.status(w))
		if _, ok := m.overlay.(hinted); ok && m.showing {
			lines = readable(lines, m.wanted)
		}
	default:
		tabs, _ := m.tabRow(w)
		lines = append(lines, tabs, m.searchLine(w))
		list, details := m.list(l), clip(strings.Join(m.details(l), "\n"), l.detailsW-1, l.details)
		if l.kind == wide {
			lines = append(lines, "┌"+strings.Repeat("─", l.listW)+"┬"+strings.Repeat("─", l.detailsW)+"┐")
			for i := range l.rows {
				lines = append(lines, "│"+list[i]+"│ "+details[i]+"│")
			}
			lines = append(lines, "└"+strings.Repeat("─", l.listW)+"┴"+strings.Repeat("─", l.detailsW)+"┘")
		} else {
			lines = append(lines, list...)
			lines = append(lines, strings.Repeat("─", w))
			for _, d := range details {
				lines = append(lines, " "+d)
			}
		}
		lines = append(lines, m.status(w))
	}
	return strings.Join(lines[:min(len(lines), h)], "\n")
}

// clip makes text exactly this wide and high.
func clip(s string, w, h int) []string {
	lines := strings.Split(s, "\n")
	out := make([]string, h)
	for i := range out {
		if i < len(lines) {
			out[i] = fit(lines[i], w)
		} else {
			out[i] = fit("", w)
		}
	}
	return out
}

// visibleQuery is the end of the search text, as much as fits.
func (m *model) visibleQuery() string {
	q := []rune(m.query)
	for width(string(q)) > max(0, m.winW-width(searchLabel)-18) {
		q = q[1:]
	}
	return string(q)
}

const searchLabel = " Search: "

func (m *model) searchLine(w int) string {
	left := style(bold, searchLabel) + m.visibleQuery()
	if m.query == "" && !m.typing {
		left = style(bold, searchLabel) + "press / and type a name"
	}
	right := ""
	if m.compare {
		right = "Original colors "
	}
	return fit(left, w-width(right)) + right
}

func (m *model) list(l layout) []string {
	out := make([]string, l.rows)
	total := len(m.themes) + len(m.actions)
	for i := range out {
		row := m.top + i
		if row >= total {
			out[i] = fit("", l.listW)
			continue
		}
		label, marks := "", ""
		if row < len(m.themes) {
			t := m.themes[row]
			label = theme.CleanText(t.Name)
			if m.tabs[m.active].ID == mineTab && m.isDraft(t.ID) {
				label += " (draft)"
			} else if m.repeated[t.Name] && t.Author != "" {
				label += " (" + theme.CleanText(t.Author) + ")"
			}
			if lowContrast(t) {
				marks += "!"
			}
			if t.Light {
				marks += "☼"
			}
			if m.favorites[t.ID] {
				marks += "★"
			}
		} else {
			label = theme.CleanText(m.actions[row-len(m.themes)].Label)
		}
		pointer := "  "
		if row == m.cur {
			pointer = "> "
		}
		if marks != "" {
			marks = " " + marks
		}
		out[i] = pointer + fit(label, l.listW-3-width(marks)) + marks + " "
		if row == m.cur {
			out[i] = style(accentCode(m.current, m.showing, m.deps.NoColor), out[i])
		}
	}
	if len(m.themes) == 0 {
		text := emptyText(m.tabs[m.active].ID)
		if m.query != "" {
			text = fmt.Sprintf("No themes match %q. Press Esc to clear.", m.query)
			if slices.Max(m.counts) > 0 {
				text = fmt.Sprintf("No match for %q in this list. Press ← or → to search the others.", m.query)
			}
		}
		for i, line := range wrap(text, l.listW-2) {
			if at := len(m.actions) + i; at < len(out) {
				out[at] = fit(" "+line, l.listW)
			}
		}
	}
	return out
}

func (m *model) details(l layout) []string {
	if len(m.themes) == 0 {
		return nil
	}
	t := m.current
	kind := "dark"
	if t.Light {
		kind = "light"
	}
	name := style(bold, theme.CleanText(t.Name))
	title := fit(name, l.detailsW-4-width(kind)) + " " + kind
	pair := "No " + tone(!t.Light) + " version"
	if p, ok := m.deps.Catalog.Pair(t.ID); ok {
		pair = strings.ToUpper(tone(p.Light)[:1]) + tone(p.Light)[1:] + " version: " + theme.CleanText(p.Name)
	}
	license := theme.CleanText(t.License)
	if license == "" || license == "unknown" {
		license = "License unknown"
	}
	if a := theme.CleanText(t.Author); a != "" {
		license += ", " + a
	}
	if t.Origin == theme.Mine {
		license = "Made by you"
	}
	if m.deletable(t) {
		license += ", downloaded (x deletes it)"
	}
	values := "Background " + t.Background.Hex() + "  Text " + t.Foreground.Hex()
	if l.kind == narrow && l.details == 2 {
		colors := swatches(t, 0, 8)
		if m.deps.NoColor {
			colors = t.Background.Hex() + " " + t.Foreground.Hex()
		}
		return []string{fit(name, l.detailsW-3-width(colors)) + " " + colors, pair + ". " + license}
	}
	if l.kind == narrow {
		colors, words := swatches(t, 0, 16), sample()
		if m.deps.NoColor {
			colors, words = values, hexValues(t, 1, 7)
		}
		return []string{title, colors, words, pair, license}
	}
	out := []string{title, ""}
	if m.deps.NoColor {
		out = append(out, hexValues(t, 0, 4), hexValues(t, 4, 8), hexValues(t, 8, 12), hexValues(t, 12, 16))
	} else {
		out = append(out, swatches(t, 0, 8), swatches(t, 8, 16), sample())
	}
	return append(out, "", values, pair, license, theme.CleanText(t.SourceURL))
}

func hexValues(t theme.Theme, from, to int) string {
	var out []string
	for _, c := range t.ANSI[from:to] {
		out = append(out, c.Hex())
	}
	return strings.Join(out, " ")
}

func (m *model) status(w int) string {
	if m.note != "" {
		return fit(" "+theme.CleanText(m.note), w)
	}
	hints := []string{"↑↓ browse", "Enter use", "Esc leave", "←→ lists", "/ search", "s light/dark", "f favorite", "c compare", "? help"}
	keep := 2
	switch {
	case m.overlay != nil:
		hints, keep = []string{"Esc back"}, 0
		if o, ok := m.overlay.(hinted); ok {
			hints = append(hints, o.hints()...)
		}
	case m.isOwnTab():
		hints = []string{"↑↓ browse", "Enter use", "Esc leave", "←→ lists", "e edit", "R rename", "x export", "d delete", "? help"}
		if m.query != "" {
			hints[2] = "Esc clear"
		}
	case m.typing:
		hints, keep = []string{"Type to search", "↑↓ browse", "Esc clear", "←→ search other lists"}, 2
	case m.query != "":
		hints[2] = "Esc clear"
	}
	for len(hints) > 1 && 1+width(strings.Join(hints, "  ")) > w {
		drop := len(hints) - 1
		if drop == keep { // never drop Esc
			drop--
			keep--
		}
		hints = append(hints[:drop], hints[drop+1:]...)
	}
	return fit(" "+strings.Join(hints, "  "), w)
}

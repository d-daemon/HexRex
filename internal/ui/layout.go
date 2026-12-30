package ui

import (
	"fmt"
	"strings"
)

type layoutKind int

const (
	tooSmall layoutKind = iota
	narrow              // details below the list
	wide                // details beside the list
)

const (
	minWidth, minHeight = 50, 12
	wideWidth           = 90
)

type layout struct {
	kind                layoutKind
	listX, listY, listW int
	rows                int // height of the list
	details             int // height of the details
	detailsW            int
}

func (m *model) layout() layout {
	w, h := m.winW, m.winH
	switch {
	case w < minWidth || h < minHeight:
		return layout{}
	case w >= wideWidth: // tabs, search, border, list, border, status
		listW := (w - 3) * 45 / 100
		return layout{kind: wide, listX: 1, listY: 3, listW: listW, rows: h - 5, details: h - 5, detailsW: w - 3 - listW}
	}
	details := 2
	if h >= 18 {
		details = 5
	}
	// tabs, search, list, line, details, status
	return layout{kind: narrow, listY: 2, listW: w, rows: h - 4 - details, details: details, detailsW: w}
}

type span struct{ tab, from, to int }

// tabRow draws the tabs and says where each one is.
func (m *model) tabRow(w int) (string, []span) {
	cells := func(allCounts bool) []string {
		var out []string
		for i, t := range m.tabs {
			if allCounts || i == m.active {
				out = append(out, fmt.Sprintf(" %s %d ", t.Title, m.counts[i]))
			} else {
				out = append(out, " "+t.Title+" ")
			}
		}
		return out
	}
	total := func(c []string) int { return width(strings.Join(c, " ")) }
	c := cells(true)
	if total(c) > w {
		c = cells(false)
	}
	first, last := 0, len(c)-1
	for total(c[first:last+1])+arrows(first, last, len(c)) > w && first < last {
		// Drop tabs from the right, but never the active one.
		if last > m.active {
			last--
		} else {
			first++
		}
	}
	line, x := "", 0
	add := func(s string) { line += s; x += width(s) }
	if first > 0 {
		add("‹")
	}
	var spans []span
	for i := first; i <= last; i++ {
		if i > first {
			add(" ")
		}
		from := x
		if i == m.active {
			x += width(c[i])
			line += style(accentCode(m.current, m.showing, m.deps.NoColor), c[i])
		} else {
			add(c[i])
		}
		spans = append(spans, span{i, from, x})
	}
	if last < len(c)-1 {
		add("›")
	}
	return fit(line, w), spans
}

func arrows(first, last, n int) int {
	a := 0
	if first > 0 {
		a++
	}
	if last < n-1 {
		a++
	}
	return a
}

// wrap breaks text into lines at spaces, and cuts words that are too long.
func wrap(s string, w int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		switch {
		case line == "":
			line = word
		case width(line)+1+width(word) <= w:
			line += " " + word
		default:
			lines, line = append(lines, line), word
		}
	}
	lines = append(lines, line)
	for i, l := range lines {
		lines[i] = strings.TrimRight(fit(l, w), " ")
	}
	return lines
}

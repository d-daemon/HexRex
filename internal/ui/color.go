package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	bold    = "1"
	reverse = "7"
	accent  = 4 // ANSI blue, for the active tab and the highlighted row
)

func style(codes, s string) string { return "\x1b[" + codes + "m" + s + "\x1b[m" }

func plain(s string) string { return ansi.Strip(s) }
func width(s string) int    { return ansi.StringWidth(s) }

// fit cuts or pads text to an exact width.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if width(s) > w {
		s = ansi.Truncate(s, w, "…")
	}
	return s + strings.Repeat(" ", max(0, w-width(s)))
}

// accentCode picks the colors of highlighted text: the accent behind, and
// the theme's text or background color on it, whichever is easier to read.
// While the original colors are showing, nobody knows their values.
func accentCode(t theme.Theme, showing, noColor bool) string {
	if !showing || noColor {
		return reverse
	}
	if theme.Contrast(t.Background, t.ANSI[accent]) >= theme.Contrast(t.Foreground, t.ANSI[accent]) {
		// No code means "text in the background color", so swap the two.
		return fmt.Sprintf("%d;%s", 30+accent, reverse)
	}
	return fmt.Sprint(40 + accent)
}

// readable gives plain text a color that can be read on the theme's
// background, if its own text color can't. Someone may be making a bad theme.
func readable(lines []string, t theme.Theme) []string {
	if theme.Contrast(t.Foreground, t.Background) >= 4.5 {
		return lines
	}
	best, code := theme.Contrast(t.Foreground, t.Background), ""
	try := func(c theme.RGB, as string) {
		if x := theme.Contrast(c, t.Background); x > best {
			best, code = x, as
		}
	}
	for i, c := range t.ANSI {
		if i < 8 {
			try(c, fmt.Sprintf("\x1b[%dm", 30+i))
		} else {
			try(c, fmt.Sprintf("\x1b[%dm", 82+i))
		}
	}
	if best < 4.5 {
		try(theme.RGB{}, "\x1b[38;2;0;0;0m")
		try(theme.RGB{R: 255, G: 255, B: 255}, "\x1b[38;2;255;255;255m")
	}
	if code == "" {
		return lines
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = code + strings.ReplaceAll(l, "\x1b[m", "\x1b[m"+code) + "\x1b[m"
	}
	return out
}

// swatch is one color block, or its value where colors are off.
func swatch(c theme.RGB, noColor bool) string {
	if noColor {
		return c.Hex()
	}
	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm  \x1b[m", c.R, c.G, c.B)
}

// swatches draws colors as backgrounds, because Rex can adjust text colors.
// They use the theme's exact values, so they're right in compare mode too.
func swatches(t theme.Theme, from, to int) string {
	var b strings.Builder
	for _, c := range t.ANSI[from:to] {
		fmt.Fprintf(&b, "\x1b[48;2;%d;%d;%dm  ", c.R, c.G, c.B)
	}
	return b.String() + "\x1b[m"
}

// sample shows words in the terminal's own colors.
func sample() string {
	out := "text"
	for i, name := range []string{"red", "green", "yellow", "blue", "magenta", "cyan"} {
		out += " " + style(fmt.Sprint(31+i), name)
	}
	return out
}

// lowContrast reports whether some text may be hard to read.
func lowContrast(t theme.Theme) bool {
	if theme.Contrast(t.Foreground, t.Background) < 7 {
		return true
	}
	for _, c := range t.ANSI[1:7] {
		if theme.Contrast(c, t.Background) < 4.5 {
			return true
		}
	}
	return false
}

package theme

import "math"

// The values of Theme.Origin. They are part of stored files too.
const (
	Builtin    = "builtin"
	Downloaded = "downloaded"
	Mine       = "mine"
)

// Theme is a terminal color theme. The JSON names are part of stored files,
// so they must not change.
type Theme struct {
	ID          string      `json:"id"` // stable, assigned by HexRex, never reused
	Name        string      `json:"name"`
	Light       bool        `json:"light"`
	Background  RGB         `json:"background"`
	Foreground  RGB         `json:"foreground"`
	Cursor      RGB         `json:"cursor"`
	CursorText  RGB         `json:"cursor_text"`
	SelectionBG RGB         `json:"selection_bg"`
	SelectionFG RGB         `json:"selection_fg"`
	ANSI        [16]RGB     `json:"ansi"`
	Extra       map[int]RGB `json:"extra,omitempty"` // colors 16 to 255, if the file sets them
	License     string      `json:"license"`         // SPDX name, or "unknown"
	Author      string      `json:"author,omitempty"`
	SourceURL   string      `json:"source_url,omitempty"`
	PairID      string      `json:"pair_id,omitempty"` // matching light or dark theme, if any
	Rank        int         `json:"rank,omitempty"`    // position in the popular list, 0 if not in it
	Origin      string      `json:"origin,omitempty"`  // Builtin, Downloaded or Mine
}

// Palette256 returns the full terminal palette. Colors 16 to 255 come from
// Extra, or else from the standard xterm palette, which is what Rex uses for
// an imported theme.
func (t Theme) Palette256() [256]RGB {
	var p [256]RGB
	copy(p[:], t.ANSI[:])
	levels := [6]uint8{0, 95, 135, 175, 215, 255}
	for i := 0; i < 216; i++ {
		p[16+i] = RGB{levels[i/36], levels[i/6%6], levels[i%6]}
	}
	for i := 0; i < 24; i++ {
		v := uint8(8 + 10*i)
		p[232+i] = RGB{v, v, v}
	}
	for i, c := range t.Extra {
		if validExtra(i) {
			p[i] = c
		}
	}
	return p
}

func validExtra(i int) bool { return i >= 16 && i <= 255 }

// isLight reports whether the background is lighter than the text. Rex picks
// a slot by its own rule, which could differ for mid-tone themes.
func isLight(background, foreground RGB) bool {
	return Luminance(background) > Luminance(foreground)
}

// Contrast returns the WCAG 2 contrast of two colors, from 1 to 21.
func Contrast(a, b RGB) float64 {
	x, y := Luminance(a), Luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// Luminance is the WCAG 2 relative luminance, from 0 to 1. Every product is
// rounded by itself, so that all processors give the same result.
func Luminance(c RGB) float64 {
	return float64(float64(0.2126*Linear(c.R))+float64(0.7152*Linear(c.G))) + float64(0.0722*Linear(c.B))
}

// Linear turns one sRGB value into linear light, from 0 to 1.
func Linear(v uint8) float64 {
	c := float64(v) / 255
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

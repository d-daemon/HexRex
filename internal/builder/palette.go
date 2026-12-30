// Package builder fills in, suggests, checks and fixes the colors of a theme
// that someone is making. A color they picked never changes unless they agree.
package builder

import (
	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/theme"
)

// Slot is one of a theme's 22 colors. 0 to 15 are the terminal colors.
type Slot int

// The slots.
const (
	Black Slot = iota
	Red
	Green
	Yellow
	Blue
	Magenta
	Cyan
	White
	BrightBlack
	BrightRed
	BrightGreen
	BrightYellow
	BrightBlue
	BrightMagenta
	BrightCyan
	BrightWhite
	Background
	Foreground
	Cursor
	CursorText
	SelectionBG
	SelectionFG
	SlotCount
)

var slotNames = [SlotCount]string{
	"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
	"bright black", "bright red", "bright green", "bright yellow", "bright blue", "bright magenta", "bright cyan", "bright white",
	"background", "text", "cursor", "cursor text", "selection", "selected text",
}

func (s Slot) String() string {
	if s < 0 || s >= SlotCount {
		return "unknown"
	}
	return slotNames[s]
}

func (s Slot) normal() bool { return s >= Red && s <= Cyan }
func (s Slot) bright() bool { return s >= BrightRed && s <= BrightCyan }

// Order is the order for going color by color.
func Order() []Slot {
	return []Slot{Background, Foreground, Red, Green, Yellow, Blue, Magenta, Cyan, BrightBlack,
		BrightRed, BrightGreen, BrightYellow, BrightBlue, BrightMagenta, BrightCyan,
		Black, White, BrightWhite, Cursor, CursorText, SelectionBG, SelectionFG}
}

// Palette is a theme in the making. It holds only arrays, so a copy is a full
// copy. No function in this package changes one in place.
type Palette struct {
	Colors [SlotCount]theme.RGB
	Locked [SlotCount]bool // picked by the user
	Seed   Slot            // the first accent. Black (0) means none
}

// Blank is a neutral starting point, with nothing locked.
func Blank(dark bool) Palette {
	bg := color.LCH{L: .96, C: .011, H: 249}
	if dark {
		bg = color.LCH{L: .23, C: .019, H: 249}
	}
	var p Palette
	p.Colors[Background] = bg.RGB()
	p, _ = Fill(p)
	return p
}

// FromTheme starts from a theme, with nothing locked. It leaves out colors 16
// to 255.
func FromTheme(t theme.Theme) Palette {
	var p Palette
	copy(p.Colors[:], t.ANSI[:])
	p.Colors[Background], p.Colors[Foreground] = t.Background, t.Foreground
	p.Colors[Cursor], p.Colors[CursorText] = t.Cursor, t.CursorText
	p.Colors[SelectionBG], p.Colors[SelectionFG] = t.SelectionBG, t.SelectionFG
	return p
}

// Theme turns the palette into a theme of the user's own.
func (p Palette) Theme(name string) theme.Theme {
	t := theme.Theme{
		Name: theme.CleanText(name), Origin: theme.Mine,
		Background: p.Colors[Background], Foreground: p.Colors[Foreground],
		Cursor: p.Colors[Cursor], CursorText: p.Colors[CursorText],
		SelectionBG: p.Colors[SelectionBG], SelectionFG: p.Colors[SelectionFG],
	}
	copy(t.ANSI[:], p.Colors[:])
	t.Light = theme.Luminance(t.Background) > theme.Luminance(t.Foreground)
	return t
}

// With sets a color and locks it.
func (p Palette) With(s Slot, c theme.RGB) Palette {
	p.Colors[s] = c
	return p.Lock(s, true)
}

// Lock marks a color as the user's own, or gives it back to HexRex.
func (p Palette) Lock(s Slot, on bool) Palette {
	p.Locked[s] = on
	if p.Seed.normal() && p.Locked[p.Seed] {
		return p
	}
	p.Seed = 0
	if s.normal() && on {
		p.Seed = s
		return p
	}
	for a := Red; a <= Cyan; a++ {
		if p.Locked[a] {
			p.Seed = a
			break
		}
	}
	return p
}

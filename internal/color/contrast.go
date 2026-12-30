package color

import "github.com/d-daemon/hexrex/internal/theme"

// IsDark reports whether white text reads at least as well as black on bg.
func IsDark(bg theme.RGB) bool {
	return theme.Contrast(theme.RGB{R: 255, G: 255, B: 255}, bg) >= theme.Contrast(theme.RGB{}, bg)
}

// Direction is a way to move a color's lightness.
type Direction int

// The two directions.
const (
	Lighter Direction = iota
	Darker
)

// Away is the direction that adds contrast with bg.
func Away(bg theme.RGB) Direction {
	if IsDark(bg) {
		return Lighter
	}
	return Darker
}

// Reached is the result of ReachContrast.
type Reached struct {
	Color theme.RGB
	L     float64 // the unrounded lightness that was reached
	OK    bool    // false if the target can't be met
}

const lightnessStep = 0.004 // our own judgment

// ReachContrast moves the lightness of c until the rounded color reaches the
// target contrast with bg, or there's no lightness left.
func ReachContrast(c LCH, bg theme.RGB, target float64, dir Direction) Reached {
	step := lightnessStep
	if dir == Darker {
		step = -step
	}
	for {
		rgb := c.RGB()
		if theme.Contrast(rgb, bg) >= target {
			return Reached{rgb, c.L, true}
		}
		c.L += step
		if !(c.L >= 0 && c.L <= 1) { // also stops on NaN
			rgb = c.RGB() // black or white, which can still be enough
			return Reached{rgb, c.L, theme.Contrast(rgb, bg) >= target}
		}
	}
}

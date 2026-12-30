package color

import "github.com/d-daemon/hexrex/internal/theme"

// Luminance is WCAG 2's relative luminance, from 0 to 1.
func Luminance(c theme.RGB) float64 {
	p := linearRGB(c)
	return sum3(0.2126, p.r, 0.7152, p.g, 0.0722, p.b)
}

// Contrast is WCAG 2's contrast ratio, from 1 to 21.
func Contrast(a, b theme.RGB) float64 {
	x, y := Luminance(a), Luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// IsDark reports whether white text reads at least as well as black on bg.
func IsDark(bg theme.RGB) bool {
	return Contrast(theme.RGB{R: 255, G: 255, B: 255}, bg) >= Contrast(theme.RGB{}, bg)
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
		if Contrast(rgb, bg) >= target {
			return Reached{rgb, c.L, true}
		}
		c.L += step
		if !(c.L >= 0 && c.L <= 1) { // also stops on NaN
			rgb = c.RGB() // black or white, which can still be enough
			return Reached{rgb, c.L, Contrast(rgb, bg) >= target}
		}
	}
}

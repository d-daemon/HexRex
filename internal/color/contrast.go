package color

import "github.com/d-daemon/hexrex/internal/theme"

func IsDark(bg theme.RGB) bool {
	return theme.Contrast(theme.RGB{R: 255, G: 255, B: 255}, bg) >= theme.Contrast(theme.RGB{}, bg)
}

type Direction int

const (
	Lighter Direction = iota
	Darker
)

func Away(bg theme.RGB) Direction {
	if IsDark(bg) {
		return Lighter
	}
	return Darker
}

type Reached struct {
	Color theme.RGB
	L     float64
	OK    bool
}

const lightnessStep = 0.004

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

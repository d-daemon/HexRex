package color

import (
	"math"

	"github.com/d-daemon/hexrex/internal/theme"
)

const gamutMargin = 0.0001

func (c LCH) InGamut() bool {
	p := c.linear()
	in := func(v float64) bool { return v >= -gamutMargin && v <= 1+gamutMargin }
	return in(p.r) && in(p.g) && in(p.b)
}

func (c LCH) Fit() LCH {
	c.L = min(1, max(0, c.L))
	if c.InGamut() {
		return c
	}
	lo, hi := 0.0, c.C
	for range 16 {
		mid := (lo + hi) / 2
		if (LCH{c.L, mid, c.H}).InGamut() {
			lo = mid
		} else {
			hi = mid
		}
	}
	c.C = lo
	return c
}

func (c LCH) RGB() theme.RGB {
	p := c.Fit().linear()
	to8 := func(v float64) uint8 { return uint8(math.RoundToEven(255 * fromLinear(min(1, max(0, v))))) }
	return theme.RGB{R: to8(p.r), G: to8(p.g), B: to8(p.b)}
}

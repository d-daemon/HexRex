package builder

import (
	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/theme"
)

func IsMidTone(bg theme.RGB) bool {
	return theme.Contrast(bg, theme.RGB{}) < textLimit && theme.Contrast(bg, theme.RGB{R: 255, G: 255, B: 255}) < textLimit
}

func BackgroundOffers(bg theme.RGB) (darker, lighter theme.RGB) {
	move := func(step, textL float64) theme.RGB {
		c := color.ToLCH(bg)
		for {
			got := c.RGB()
			b := color.ToLCH(got)
			text := color.LCH{L: textL, C: min(.02, b.C), H: b.H}.RGB()
			if theme.Contrast(text, got) >= textGoal || c.L < 0 || c.L > 1 {
				return got
			}
			c.L += step
		}
	}
	return move(-.004, typicalDark.textStart), move(.004, typicalLight.textStart)
}

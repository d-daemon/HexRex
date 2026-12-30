package builder

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/theme"
)

func TestIsMidTone(t *testing.T) {
	for in, want := range map[string]bool{"808080": true, "1a1b26": false, "fbf1c7": false, "000000": false, "ffffff": false} {
		if IsMidTone(hex(in)) != want {
			t.Errorf("%s: want %v", in, want)
		}
	}
}

func TestBackgroundOffers(t *testing.T) {
	r := rand.New(rand.NewPCG(4, 4))
	for n := 0; n < 1000; {
		bg := randomColor(r)
		if !IsMidTone(bg) {
			continue
		}
		n++
		darker, lighter := BackgroundOffers(bg)
		from := color.ToLCH(bg)
		for _, c := range []theme.RGB{darker, lighter} {
			now := color.ToLCH(c)
			p, report := Fill(Palette{}.With(Background, c))
			if report.MidTone || theme.Contrast(p.Colors[Foreground], c) < textGoal {
				t.Errorf("%s: the offer %s doesn't work", bg.Hex(), c.Hex())
			}
			// Rounding to 8 bits turns the hue of weak colors a little.
			if min(from.C, now.C) > .04 && math.Abs(color.HueDelta(from.H, now.H)) > 3 {
				t.Errorf("%s: the hue of %s changed from %.1f to %.1f", bg.Hex(), c.Hex(), from.H, now.H)
			}
		}
		if !(color.ToLCH(darker).L < from.L && from.L < color.ToLCH(lighter).L) {
			t.Errorf("%s: %s and %s", bg.Hex(), darker.Hex(), lighter.Hex())
		}
	}
}

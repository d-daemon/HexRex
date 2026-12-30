package builder

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/theme"
)

// gray has at least the given contrast with black, and the next darker gray doesn't.
func gray(contrast float64) (above, below theme.RGB) {
	for v := 1; v < 256; v++ {
		g := theme.RGB{R: uint8(v), G: uint8(v), B: uint8(v)}
		if theme.Contrast(g, theme.RGB{}) >= contrast {
			return g, theme.RGB{R: uint8(v - 1), G: uint8(v - 1), B: uint8(v - 1)}
		}
	}
	panic("no such gray")
}

func good() Palette {
	p, _, _ := Start(theme.RGB{}, []theme.RGB{hex("7aa2f7")})
	return p
}

func TestCheckLimits(t *testing.T) {
	if got := Check(good()); len(got) != 0 {
		t.Fatalf("a generated theme warns: %+v", got)
	}
	type limit struct{ warn, strong float64 }
	limitsWanted := map[Slot]limit{Foreground: {7, 4.5}, BrightBlack: {4.5, 3}, Cursor: {3, 0}}
	for s := Red; s <= Cyan; s++ {
		limitsWanted[s], limitsWanted[s+8] = limit{4.5, 3}, limit{4.5, 3}
	}
	for _, s := range Order() {
		only := func(c theme.RGB) *Warning {
			for _, w := range Check(good().With(s, c)) {
				if w.Kind == LowContrast && w.Slot == s {
					return &w
				}
			}
			return nil
		}
		want, ok := limitsWanted[s]
		if s == Background {
			continue
		}
		if !ok {
			if w := only(theme.RGB{}); w != nil {
				t.Errorf("%s should never warn: %+v", s, w)
			}
			continue
		}
		above, below := gray(want.warn)
		if w := only(above); w != nil {
			t.Errorf("%s just above the limit: %+v", s, w)
		}
		if w := only(below); w == nil || w.Strong || w.Limit != want.warn || w.Other != Background || w.Color != below {
			t.Errorf("%s just below the limit: %+v", s, w)
		}
		if want.strong > 0 {
			above, below = gray(want.strong)
			if w := only(above); w == nil || w.Strong {
				t.Errorf("%s just above the strong limit: %+v", s, w)
			}
			if w := only(below); w == nil || !w.Strong {
				t.Errorf("%s just below the strong limit: %+v", s, w)
			}
		} else if w := only(theme.RGB{}); w == nil || w.Strong {
			t.Errorf("%s: %+v", s, w)
		}
	}
}

func TestCheckRedGreen(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 7))
	both := map[bool]int{}
	for range 3000 {
		a, b := randomAccent(r, true), randomAccent(r, true)
		d := color.RedGreenDistance(a, b)
		warned := slices.ContainsFunc(Check(good().With(Red, a).With(Green, b)), func(w Warning) bool {
			return w.Kind == RedGreen && w.Slot == Red && w.Other == Green && !w.Strong && w.Value == d && w.Limit == .05
		})
		if warned != (d < .05) {
			t.Errorf("%s and %s, distance %f: warned %v", a.Hex(), b.Hex(), d, warned)
		}
		both[warned]++
	}
	if both[true] < 50 || both[false] < 50 {
		t.Errorf("only one outcome was tested: %v", both)
	}
}

func TestCheckOrder(t *testing.T) {
	p := good()
	p.Colors[Background] = hex("808080")
	for _, s := range []Slot{Foreground, Yellow, Cursor} {
		p.Colors[s] = hex("828282")
	}
	p.Colors[Red], p.Colors[Green] = hex("ddaaaa"), hex("ddaaab")
	got := Check(p)
	seen := map[Warning]bool{}
	stage := 0 // mid-tone, strong, others in order, red and green
	last := -1
	for i, w := range got {
		now := 2
		switch {
		case w.Kind == MidTone:
			now = 0
		case w.Kind == RedGreen:
			now = 3
		case w.Strong:
			now = 1
		}
		at := slices.Index(Order(), w.Slot)
		if now < stage || now == stage && at < last || seen[w] {
			t.Errorf("%d is out of order: %+v", i, w)
		}
		stage, last, seen[w] = now, at, true
	}
	if got[0].Kind != MidTone || got[len(got)-1].Kind != RedGreen || !slices.Equal(got, Check(p)) {
		t.Errorf("%+v", got)
	}
}

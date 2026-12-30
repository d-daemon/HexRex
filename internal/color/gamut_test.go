package color

import (
	"math/rand/v2"
	"testing"
)

func TestFitPrototype(t *testing.T) {
	for in, want := range map[LCH]string{{.7, .4, 30}: "#ff6551", {.5, .3, 200}: "#007176", {1.2, .1, 50}: "#ffffff"} {
		if got := in.RGB().Hex(); got != want {
			t.Errorf("%+v: got %s, want %s", in, got, want)
		}
	}
}

func TestFit(t *testing.T) {
	r := rand.New(rand.NewPCG(2, 2))
	in := []LCH{{0, .3, 100}, {1, .3, 100}, {0, 0, 0}, {1, 0, 0}, {-5, .1, 3}, {5, .1, 3}}
	for range 1000 {
		in = append(in, randomLCH(r))
	}
	for _, c := range in {
		got := c.Fit()
		if got.H != c.H || got.L != min(1, max(0, c.L)) || got.C > c.C || !got.InGamut() {
			t.Errorf("%+v became %+v", c, got)
		}
		if c.L >= 0 && c.L <= 1 && c.InGamut() && got != c {
			t.Errorf("%+v already fit, but became %+v", c, got)
		}
	}
}

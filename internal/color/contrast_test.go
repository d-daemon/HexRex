package color

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/d-daemon/hexrex/internal/theme"
)

func TestReachContrast(t *testing.T) {
	r := rand.New(rand.NewPCG(4, 4))
	reached := 0
	for range 1000 {
		c, bg, target, dir := randomLCH(r).Fit(), random(r), 1+r.Float64()*14, Direction(r.IntN(2))
		got := ReachContrast(c, bg, target, dir)
		if dir == Lighter && got.L < c.L || dir == Darker && got.L > c.L {
			t.Fatalf("%+v moved the wrong way: %+v", c, got)
		}
		if theme.Contrast(c.RGB(), bg) >= target && (got.L != c.L || got.Color != c.RGB()) {
			t.Errorf("%+v already passed, but moved to %+v", c, got)
		}
		if got.OK {
			reached++
		}
		if got.OK != (theme.Contrast(got.Color, bg) >= target) {
			t.Errorf("%+v on %s: %+v doesn't tell the truth about %f", c, bg.Hex(), got, target)
		}
	}
	if reached < 200 || reached > 950 {
		t.Errorf("only one outcome was really tested: %d of 1000", reached)
	}
}

func TestReachContrastImpossible(t *testing.T) {
	gray := hex("#808080")
	for dir, want := range map[Direction]string{Lighter: "#ffffff", Darker: "#000000"} {
		if got := ReachContrast(LCH{.6, .1, 20}, gray, 10, dir); got.OK || got.Color.Hex() != want {
			t.Errorf("%+v", got)
		}
	}
	if got := ReachContrast(LCH{math.NaN(), 0, 0}, gray, 10, Lighter); got.OK {
		t.Errorf("%+v", got)
	}
}

func TestIsDark(t *testing.T) {
	for in, dark := range map[string]bool{"#000000": true, "#1a1b26": true, "#ffffff": false, "#fbf1c7": false, "#808080": false} {
		want := map[bool]Direction{true: Lighter, false: Darker}[dark]
		if IsDark(hex(in)) != dark || Away(hex(in)) != want {
			t.Errorf("%s", in)
		}
	}
}

func BenchmarkReachContrast(b *testing.B) {
	bg := hex("#1a1b26")
	b.ReportAllocs()
	for b.Loop() {
		ReachContrast(LCH{.3, .12, 264}, bg, 4.5, Lighter)
	}
}

package color

import (
	"math"
	"math/rand/v2"
	"testing"

	colorful "github.com/lucasb-eyer/go-colorful"

	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/theme"
)

func hex(s string) theme.RGB {
	c, err := theme.ParseHex(s)
	if err != nil {
		panic(err)
	}
	return c
}

func near(a, b, tolerance float64) bool { return math.Abs(a-b) <= tolerance }

func random(r *rand.Rand) theme.RGB {
	return theme.RGB{R: uint8(r.IntN(256)), G: uint8(r.IntN(256)), B: uint8(r.IntN(256))}
}

func randomLCH(r *rand.Rand) LCH {
	return LCH{r.Float64()*1.2 - 0.1, r.Float64() * 0.4, r.Float64() * 360}
}

// TestLabReference uses the web platform tests for CSS Color 4, at
// https://github.com/web-platform-tests/wpt/tree/master/css/css-color
// (oklab-001 to 007 and oklch-001 to 007, read December 30, 2026). They print
// sRGB in percent with three decimals.
func TestLabReference(t *testing.T) {
	polar := func(l, a, b float64) LCH { return LCH{l, math.Hypot(a, b), wrap(math.Atan2(b, a) * 180 / math.Pi)} }
	for _, c := range []struct {
		in      LCH
		r, g, b float64
	}{
		{polar(0.50, 0.05, 0), 48.477, 34.29, 38.412},
		{polar(0.70, -0.1, 0), 29.264, 70.096, 63.017},
		{polar(0.70, 0, 0.125), 73.942, 60.484, 19.65},
		{polar(0.55, 0, -0.2), 27.888, 38.072, 89.414},
		{LCH{0.50, 0.2, 0}, 70.492, 2.351, 37.073},
		{LCH{0.50, 0.2, 270}, 23.056, 31.73, 82.628},
		{LCH{0.80, 0.15, 160}, 32.022, 85.805, 61.147},
		{LCH{0.55, 0.15, 345}, 67.293, 27.791, 52.28},
	} {
		p := c.in.linear()
		if r, g, b := 100*fromLinear(p.r), 100*fromLinear(p.g), 100*fromLinear(p.b); !near(r, c.r, .01) || !near(g, c.g, .01) || !near(b, c.b, .01) {
			t.Errorf("%+v: got %.3f %.3f %.3f, want %+v", c.in, r, g, b, c)
		}
	}
	green, lch := ToLab(hex("#008000")), ToLCH(hex("#008000"))
	if !near(green.L, .51975, .00002) || !near(green.A, -.1403, .0001) || !near(green.B, .10768, .0001) || !near(lch.C, .17686, .0001) || !near(lch.H, 142.495, .01) {
		t.Errorf("#008000: %+v %+v", green, lch)
	}
}

func TestLCHPrototype(t *testing.T) {
	for in, want := range map[string]LCH{
		"#ff0000": {0.627955, 0.257683, 29.2339}, "#00ff00": {0.866440, 0.294827, 142.4953}, "#0000ff": {0.452014, 0.313214, 264.0520},
		"#7aa2f7": {0.718977, 0.132159, 264.2022}, "#ffffff": {L: 1}, "#808080": {L: 0.599871},
	} {
		got := ToLCH(hex(in))
		if !near(got.L, want.L, 1e-6) || !near(got.C, want.C, 1e-6) || want.C > 0 && !near(got.H, want.H, 1e-4) {
			t.Errorf("%s: got %+v, want %+v", in, got, want)
		}
	}
}

func TestAgainstColorful(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	for range 1000 {
		c := random(r)
		l, ch, _ := colorful.Color{R: float64(c.R) / 255, G: float64(c.G) / 255, B: float64(c.B) / 255}.OkLch()
		if got := ToLCH(c); !near(got.L, l, .001) || !near(got.C, ch, .001) {
			t.Errorf("%s: %+v, go-colorful says %f %f", c.Hex(), got, l, ch)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	same := func(c theme.RGB) {
		if got := ToLCH(c).RGB(); got != c {
			t.Errorf("%s became %s", c.Hex(), got.Hex())
		}
	}
	for r := 0; r < 256; r += 15 {
		for g := 0; g < 256; g += 15 {
			for b := 0; b < 256; b += 15 {
				same(theme.RGB{R: uint8(r), G: uint8(g), B: uint8(b)})
			}
		}
	}
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range cat.All() {
		for _, c := range append(x.ANSI[:], x.Background, x.Foreground, x.Cursor, x.CursorText, x.SelectionBG, x.SelectionFG) {
			same(c)
		}
	}
}

func TestHueDelta(t *testing.T) {
	for _, c := range [][3]float64{{10, 350, 20}, {350, 10, -20}, {180, 0, -180}, {0, 180, -180}, {90, 90, 0}, {0, 0.5, -0.5}} {
		if got := HueDelta(c[0], c[1]); !near(got, c[2], 1e-9) {
			t.Errorf("%v: %v", c, got)
		}
	}
	if h := wrap(-1e-17); h != 0 {
		t.Errorf("a tiny negative angle became %v", h)
	}
}

func TestDistance(t *testing.T) {
	if d := Distance(hex("#000000"), hex("#ffffff")); !near(d, 1, 1e-6) {
		t.Errorf("black to white: %v", d)
	}
	if d := Distance(hex("#123456"), hex("#123456")); d != 0 {
		t.Errorf("to itself: %v", d)
	}
}

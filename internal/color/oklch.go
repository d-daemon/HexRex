package color

import (
	"math"

	"github.com/d-daemon/hexrex/internal/theme"
)

// Lab is a color in OKLab. L goes from 0 to 1.
type Lab struct{ L, A, B float64 }

// LCH is a color in OKLCH: lightness from 0 to 1, chroma (0 is gray), and hue
// in degrees, from 0 up to 360. The hue of a near-gray is only noise.
type LCH struct{ L, C, H float64 }

type linear struct{ r, g, b float64 }

func toLinear(v uint8) float64 {
	c := float64(v) / 255
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func fromLinear(c float64) float64 {
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return float64(1.055*math.Pow(c, 1/2.4)) - 0.055
}

func linearRGB(c theme.RGB) linear { return linear{toLinear(c.R), toLinear(c.G), toLinear(c.B)} }

// sum3 is ax + by + cz, with every product rounded by itself.
func sum3(a, x, b, y, c, z float64) float64 {
	return float64(float64(a*x)+float64(b*y)) + float64(c*z)
}

func (c linear) lab() Lab {
	l := math.Cbrt(sum3(0.4122214708, c.r, 0.5363325363, c.g, 0.0514459929, c.b))
	m := math.Cbrt(sum3(0.2119034982, c.r, 0.6806995451, c.g, 0.1073969566, c.b))
	s := math.Cbrt(sum3(0.0883024619, c.r, 0.2817188376, c.g, 0.6299787005, c.b))
	return Lab{
		sum3(0.2104542553, l, 0.7936177850, m, -0.0040720468, s),
		sum3(1.9779984951, l, -2.4285922050, m, 0.4505937099, s),
		sum3(0.0259040371, l, 0.7827717662, m, -0.8086757660, s),
	}
}

func (c LCH) linear() linear {
	h := c.H * (math.Pi / 180)
	a, b := c.C*math.Cos(h), c.C*math.Sin(h)
	cube := func(v float64) float64 { return float64(v*v) * v }
	l := cube(sum3(1, c.L, 0.3963377774, a, 0.2158037573, b))
	m := cube(sum3(1, c.L, -0.1055613458, a, -0.0638541728, b))
	s := cube(sum3(1, c.L, -0.0894841775, a, -1.2914855480, b))
	return linear{
		sum3(4.0767416621, l, -3.3077115913, m, 0.2309699292, s),
		sum3(-1.2684380046, l, 2.6097574011, m, -0.3413193965, s),
		sum3(-0.0041960863, l, -0.7034186147, m, 1.7076147010, s),
	}
}

// ToLab converts a color to OKLab.
func ToLab(c theme.RGB) Lab { return linearRGB(c).lab() }

// ToLCH converts a color to OKLCH.
func ToLCH(c theme.RGB) LCH {
	p := ToLab(c)
	return LCH{p.L, math.Hypot(p.A, p.B), wrap(math.Atan2(p.B, p.A) * (180 / math.Pi))}
}

// wrap moves an angle into 0 up to 360.
func wrap(h float64) float64 {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	if h >= 360 { // a tiny negative number rounds up to 360
		h = 0
	}
	return h
}

// HueDelta is a minus b, the short way around: from -180 up to 180.
func HueDelta(a, b float64) float64 { return wrap(a-b+180) - 180 }

// Distance is how different two colors look: the straight line between them
// in OKLab. CSS Color 4 calls 0.02 just noticeable.
func Distance(a, b theme.RGB) float64 { return ToLab(a).distance(ToLab(b)) }

func (p Lab) distance(q Lab) float64 {
	l, a, b := p.L-q.L, p.A-q.A, p.B-q.B
	return math.Sqrt(sum3(l, l, a, a, b, b))
}

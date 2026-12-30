package color

import "github.com/d-daemon/hexrex/internal/theme"

// Vision is a kind of red-green color blindness.
type Vision int

// The two kinds that are simulated, both at full strength.
const (
	Protan Vision = iota
	Deutan
)

var visions = [2][9]float64{
	Protan: {
		0.152286, 1.052583, -0.204868,
		0.114503, 0.786281, 0.099216,
		-0.003882, -0.048116, 1.051998,
	},
	Deutan: {
		0.367322, 0.860646, -0.227968,
		0.280085, 0.672501, 0.047413,
		-0.011820, 0.042940, 0.968881,
	},
}

// Simulate is roughly how a color looks with a kind of color blindness. It's
// a model, and doesn't show that a theme works for everyone.
func Simulate(c theme.RGB, v Vision) Lab {
	p, m := linearRGB(c), &visions[v]
	row := func(i int) float64 { return min(1, max(0, sum3(m[i], p.r, m[i+1], p.g, m[i+2], p.b))) }
	return linear{row(0), row(3), row(6)}.lab()
}

// RedGreenDistance is how different two colors look with the kind of color
// blindness that confuses them more.
func RedGreenDistance(a, b theme.RGB) float64 {
	return min(Simulate(a, Protan).distance(Simulate(b, Protan)), Simulate(a, Deutan).distance(Simulate(b, Deutan)))
}

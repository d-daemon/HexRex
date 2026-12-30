package color

import (
	"math/rand/v2"
	"testing"

	"github.com/d-daemon/hexrex/internal/theme"
)

// The matrices were compared with the severity 1.0 rows on the authors' page
// (see doc.go) on December 30, 2026. This test only guards against typos.
func TestMatrices(t *testing.T) {
	for v, m := range visions {
		for row := 0; row < 9; row += 3 {
			if sum := m[row] + m[row+1] + m[row+2]; !near(sum, 1, 2e-6) {
				t.Errorf("vision %d, row %d adds up to %f", v, row/3, sum)
			}
		}
	}
}

func TestGraysUnchanged(t *testing.T) {
	for v := range 256 {
		g := theme.RGB{R: uint8(v), G: uint8(v), B: uint8(v)}
		if Simulate(g, Protan).distance(ToLab(g)) > .0001 || Simulate(g, Deutan).distance(ToLab(g)) > .0001 {
			t.Errorf("gray %d changed", v)
		}
	}
}

func TestRedGreenPrototype(t *testing.T) {
	for in, want := range map[[2]string]float64{{"#ff0000", "#00ff00"}: 0.222155, {"#cc6666", "#66aa66"}: 0.037758} {
		if got := RedGreenDistance(hex(in[0]), hex(in[1])); !near(got, want, 1e-6) {
			t.Errorf("%v: %f, want %f", in, got, want)
		}
	}
}

func TestRedGreenIsWorstCase(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 5))
	for range 1000 {
		a, b := random(r), random(r)
		p, d := Simulate(a, Protan).distance(Simulate(b, Protan)), Simulate(a, Deutan).distance(Simulate(b, Deutan))
		if RedGreenDistance(a, b) != min(p, d) || RedGreenDistance(a, b) != RedGreenDistance(b, a) {
			t.Errorf("%s and %s", a.Hex(), b.Hex())
		}
	}
}

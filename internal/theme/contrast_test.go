package theme

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestContrast(t *testing.T) {
	black, white, gray := RGB{}, RGB{255, 255, 255}, RGB{0x77, 0x77, 0x77}
	for _, tc := range []struct {
		a, b            RGB
		want, tolerance float64
	}{
		{black, white, 21, 1e-9}, {white, black, 21, 1e-9}, {gray, gray, 1, 0},
		{gray, white, 4.4781, 1e-4}, // these two from m.py
		{RGB{0x76, 0x76, 0x76}, white, 4.5422, 1e-4},
		// WCAG technique G183, example 2: "it has a contrast of 3.9:1"
		// https://www.w3.org/WAI/WCAG22/Techniques/general/G183
		{RGB{0x33, 0x66, 0xcc}, black, 3.9, 0.05},
	} {
		if got := Contrast(tc.a, tc.b); math.Abs(got-tc.want) > tc.tolerance {
			t.Errorf("Contrast(%v, %v) = %f, want %f", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestContrastSymmetric(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 3))
	random := func() RGB { return RGB{uint8(r.IntN(256)), uint8(r.IntN(256)), uint8(r.IntN(256))} }
	for range 1000 {
		a, b := random(), random()
		if Contrast(a, b) != Contrast(b, a) || Contrast(a, a) != 1 {
			t.Errorf("%s and %s", a.Hex(), b.Hex())
		}
	}
}

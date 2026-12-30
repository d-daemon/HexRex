package theme

import (
	"math"
	"testing"
)

func TestContrast(t *testing.T) {
	black, white, gray := RGB{}, RGB{255, 255, 255}, RGB{0x77, 0x77, 0x77}
	for _, tc := range []struct {
		a, b RGB
		want float64
	}{{black, white, 21}, {white, black, 21}, {gray, gray, 1}, {gray, white, 4.48}} {
		if got := Contrast(tc.a, tc.b); math.Abs(got-tc.want) > 0.01 {
			t.Errorf("Contrast(%v, %v) = %.3f, want %.2f", tc.a, tc.b, got, tc.want)
		}
	}
}

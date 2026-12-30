package builder

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/theme"
)

func hex(s string) theme.RGB {
	if s[0] != '#' {
		s = "#" + s
	}
	c, err := theme.ParseHex(s)
	if err != nil {
		panic(err)
	}
	return c
}

func between2(r *rand.Rand, lo, hi float64) float64 { return lo + r.Float64()*(hi-lo) }

func randomBG(r *rand.Rand, dark bool) theme.RGB {
	lo, hi := .88, 1.0
	if dark {
		lo, hi = .10, .33
	}
	return color.LCH{L: between2(r, lo, hi), C: between2(r, 0, .06), H: between2(r, 0, 360)}.RGB()
}

func randomAccent(r *rand.Rand, dark bool) theme.RGB {
	lo, hi := .40, .55
	if dark {
		lo, hi = .65, .85
	}
	return color.LCH{L: between2(r, lo, hi), C: between2(r, .08, .20), H: between2(r, 0, 360)}.RGB()
}

func randomColor(r *rand.Rand) theme.RGB {
	return theme.RGB{R: uint8(r.IntN(256)), G: uint8(r.IntN(256)), B: uint8(r.IntN(256))}
}

// wild is a palette with any colors and any locks.
func wild(r *rand.Rand) Palette {
	var p Palette
	for s := range p.Colors {
		p.Colors[s] = randomColor(r)
	}
	for range r.IntN(12) {
		p = p.Lock(Slot(r.IntN(int(SlotCount))), true)
	}
	return p
}

func TestFillKeepsLockedColors(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	for range 1000 {
		p := wild(r)
		got, report := Fill(p)
		for s := range p.Colors {
			if (p.Locked[s] || Slot(s) == Background) && got.Colors[s] != p.Colors[s] {
				t.Fatalf("%s changed from %s to %s", Slot(s), p.Colors[s].Hex(), got.Colors[s].Hex())
			}
		}
		if got.Locked != p.Locked || got.Seed != p.Seed {
			t.Fatal("the locks changed")
		}
		again, report2 := Fill(got)
		if again != got || report2 != report {
			t.Fatalf("filling twice gave something else:\n%+v\n%+v", got, again)
		}
	}
}

func TestFillContrast(t *testing.T) {
	r := rand.New(rand.NewPCG(2, 2))
	for _, dark := range []bool{true, false} {
		for i := range 1000 {
			accents := []theme.RGB{randomAccent(r, dark), randomAccent(r, dark)}[:1+i%2]
			p, report, err := Start(randomBG(r, dark), accents)
			if err != nil || report.Dark != dark || report.MidTone || !report.ContrastOK {
				t.Fatalf("%+v %v", report, err)
			}
			bg := p.Colors[Background]
			for _, s := range Order() {
				goal, _ := limits(s)
				want := map[bool]float64{true: goal}[!p.Locked[s]]
				if s == Foreground {
					want = 10
				}
				if got := theme.Contrast(p.Colors[s], bg); got < want {
					t.Errorf("%s on %s, accents %v: %s has %.2f", s, bg.Hex(), accents, p.Colors[s].Hex(), got)
				}
			}
			if got := theme.Contrast(p.Colors[SelectionFG], p.Colors[SelectionBG]); got < accentGoal {
				t.Errorf("selected text on %s has %.2f", p.Colors[SelectionBG].Hex(), got)
			}
			if color.Distance(p.Colors[SelectionBG], bg) < tooClose {
				t.Errorf("on %s the selection %s can't be seen", bg.Hex(), p.Colors[SelectionBG].Hex())
			}
		}
	}
}

func TestLightAccents(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 3))
	for i := range 2000 {
		accents := []theme.RGB{randomAccent(r, false), randomAccent(r, false)}[:1+i%2]
		p, _, err := Start(randomBG(r, false), accents)
		if err != nil {
			t.Fatal(err)
		}
		if p.Locked[Red] || p.Locked[Green] {
			continue // the user's own color limits what can be done
		}
		red, green := color.ToLCH(p.Colors[Red]), color.ToLCH(p.Colors[Green])
		if d := color.RedGreenDistance(p.Colors[Red], p.Colors[Green]); d < redGreenLimit {
			t.Errorf("on %s, accents %v: %s and %s are only %.3f apart", p.Colors[Background].Hex(), accents, p.Colors[Red].Hex(), p.Colors[Green].Hex(), d)
		}
		if red.L < darkestAccent-.01 || green.L < .42 {
			t.Errorf("on %s, accents %v: %s or %s looks black", p.Colors[Background].Hex(), accents, p.Colors[Red].Hex(), p.Colors[Green].Hex())
		}
	}
	// The owner's example. This green was #1c4800, which looked black.
	p, _, _ := Start(hex("fbf1c7"), []theme.RGB{hex("79740e")})
	if g := color.ToLCH(p.Colors[Green]); g.L < .5 || math.Abs(color.HueDelta(g.H, 148)) > 15 {
		t.Errorf("green is %s", p.Colors[Green].Hex())
	}
}

func TestStart(t *testing.T) {
	bg, red := hex("1a1b26"), hex("ff0000")
	for _, accents := range [][]theme.RGB{nil, {red, red, red}} {
		if _, _, err := Start(bg, accents); err == nil {
			t.Errorf("%d accents were accepted", len(accents))
		}
	}
	// Two of the same hue take neighboring slots, unchanged.
	p, _, err := Start(bg, []theme.RGB{red, hex("ee1111")})
	if err != nil || p.Seed != Red || p.Colors[Red] != red || !p.Locked[Red] || !p.Locked[Background] {
		t.Errorf("%+v %v", p, err)
	}
	second := 0
	for s := Green; s <= Cyan; s++ {
		if p.Locked[s] && p.Colors[s] == hex("ee1111") {
			second++
		}
	}
	if second != 1 {
		t.Error("the second accent has no place")
	}
}

func TestGrayAccents(t *testing.T) {
	bg := hex("202020")
	p, _, _ := Start(bg, []theme.RGB{hex("aaaaaa"), hex("aaaaab")})
	if p.Seed != Blue || !p.Locked[Blue] || !p.Locked[Magenta] {
		t.Errorf("grays went to the wrong places: %+v", p.Locked)
	}
	// Their hue is noise, so it must not turn the others.
	q, _, _ := Start(bg, []theme.RGB{hex("aaaaaa"), hex("abaaaa")})
	for s := Red; s <= Cyan; s++ {
		if !p.Locked[s] && color.Distance(p.Colors[s], q.Colors[s]) > .01 {
			t.Errorf("%s depends on noise: %s or %s", s, p.Colors[s].Hex(), q.Colors[s].Hex())
		}
	}
}

func BenchmarkFill(b *testing.B) {
	p, _, _ := Start(hex("1a1b26"), []theme.RGB{hex("7aa2f7")})
	b.ReportAllocs()
	for b.Loop() {
		Fill(p)
	}
}

func BenchmarkFillSlow(b *testing.B) { // many red and green rounds
	p, _, _ := Start(hex("fbf1c7"), []theme.RGB{hex("b57614")})
	for b.Loop() {
		Fill(p)
	}
}

package builder

import (
	"errors"
	"math/rand/v2"
	"testing"

	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/theme"
)

func TestFixOne(t *testing.T) {
	r := rand.New(rand.NewPCG(8, 8))
	solved, unsolved := 0, 0
	for i := range 1000 {
		p := wild(r)
		if i%2 == 0 {
			p.Colors[Background] = randomBG(r, i%4 == 0)
		}
		for _, w := range Check(p) {
			f := FixOne(p, w)
			if w.Kind == MidTone {
				if len(f.Changes) != 0 || f.Solved {
					t.Fatalf("a mid-tone background has a fix: %+v", f)
				}
				continue
			}
			now, err := Apply(p, f, true)
			if err != nil {
				t.Fatal(err)
			}
			left := false
			for _, x := range Check(now) {
				left = left || x.Kind == w.Kind && x.Slot == w.Slot
			}
			if left == f.Solved {
				t.Errorf("%+v: solved %v, but the warning is still there: %v", w, f.Solved, left)
			}
			for _, c := range f.Changes {
				if c.Slot != w.Slot && c.Slot != w.Other || c.Slot == Background || c.Old == c.New || c.Locked != p.Locked[c.Slot] {
					t.Errorf("%+v: %+v", w, c)
				}
			}
			if f.Solved {
				solved++
			} else {
				unsolved++
			}
		}
	}
	if solved < 500 || unsolved < 20 {
		t.Errorf("solved %d, unsolved %d: one outcome was hardly tested", solved, unsolved)
	}
}

func TestFixAll(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 9))
	solved := 0
	for i := range 1000 {
		p := wild(r)
		if i%2 == 0 {
			p.Colors[Background] = randomBG(r, i%4 == 0)
		}
		f := FixAll(p)
		seen := map[Slot]bool{}
		for _, c := range f.Changes {
			if seen[c.Slot] || c.Old != p.Colors[c.Slot] {
				t.Fatalf("%+v", f)
			}
			seen[c.Slot] = true
		}
		now, err := Apply(p, f, true)
		if err != nil || now.Locked != p.Locked {
			t.Fatal(err, "or the locks changed")
		}
		clean := true
		for _, w := range Check(now) {
			clean = clean && w.Kind == MidTone
		}
		if clean != f.Solved {
			t.Errorf("solved %v, but %+v", f.Solved, Check(now))
		}
		if f.Solved {
			solved++
		}
	}
	if solved < 400 {
		t.Errorf("only %d of 1000 were solved", solved)
	}
}

func TestApplyAsksForLockedColors(t *testing.T) {
	dim := hex("333333")
	p := good().With(Foreground, dim)
	f := FixAll(p)
	if len(f.Changes) != 1 || !f.TouchesLocked() || !f.Solved {
		t.Fatalf("%+v", f)
	}
	if got, err := Apply(p, f, false); !errors.Is(err, ErrLocked) || got != p {
		t.Errorf("%v", err)
	}
	f.Changes[0].Locked = false // must not get around the lock
	if got, err := Apply(p, f, false); !errors.Is(err, ErrLocked) || got != p {
		t.Errorf("%v", err)
	}
	got, err := Apply(p, f, true)
	if err != nil || !got.Locked[Foreground] || got.Colors[Foreground] != f.Changes[0].New || p.Colors[Foreground] != dim {
		t.Errorf("%v", err)
	}
	if again, err := Apply(got, f, true); !errors.Is(err, ErrStale) || again != got {
		t.Errorf("applied twice: %v", err)
	}
	if f := FixAll(good()); len(f.Changes) != 0 || !f.Solved || f.TouchesLocked() {
		t.Errorf("nothing to fix: %+v", f)
	}
	if _, err := Apply(p, Fix{Changes: []Change{{Slot: SlotCount}}}, true); err == nil {
		t.Error("a slot that doesn't exist")
	}
}

func TestFixRedGreenPrefersGeneratedColors(t *testing.T) {
	r := rand.New(rand.NewPCG(10, 10))
	tested := 0
	for range 3000 {
		a, b := randomAccent(r, true), randomAccent(r, true)
		if color.RedGreenDistance(a, b) >= redGreenLimit {
			continue
		}
		p := good()
		p.Colors[Red], p.Colors[Green] = a, b
		find := func(p Palette) Fix { return FixOne(p, Warning{Kind: RedGreen, Slot: Red, Other: Green}) }
		if f := find(p); f.TouchesLocked() || len(f.Changes) > 1 {
			t.Fatalf("nothing locked: %+v", f)
		}
		f := find(p.Lock(Green, true))
		if f.TouchesLocked() {
			// Then red alone must not be enough.
			only := p.Lock(Green, true)
			for _, c := range []theme.RGB{a} {
				x := color.ToLCH(c)
				for range redGreenTries {
					x.L -= redGreenStep
					if y := x.RGB(); theme.Contrast(y, only.Colors[Background]) >= accentGoal && color.RedGreenDistance(y, b) >= redGreenLimit {
						t.Fatalf("%s and %s: red alone was enough, but %+v", a.Hex(), b.Hex(), f)
					}
				}
			}
		}
		if f := find(p.Lock(Green, true).Lock(Red, true)); len(f.Changes) > 0 && !f.TouchesLocked() {
			t.Fatalf("both locked: %+v", f)
		}
		tested++
	}
	if tested < 50 {
		t.Errorf("only %d pairs", tested)
	}
}

package builder

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/theme"
)

func TestThemeAndBack(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 3))
	for range 200 {
		p := wild(r)
		made := p.Theme("My\x1b[31m Theme")
		if made.Name != theme.CleanText("My\x1b[31m Theme") || made.Origin != "mine" || made.Extra != nil {
			t.Fatalf("%+v", made)
		}
		if got := FromTheme(made); got.Colors != p.Colors || got.Locked != ([SlotCount]bool{}) || got.Seed != 0 {
			t.Fatalf("%+v became %+v", p, got)
		}
		var b bytes.Buffer
		if err := made.WriteGhostty(&b); err != nil {
			t.Fatal(err)
		}
		read, err := theme.ParseGhostty("x", &b)
		if err != nil || FromTheme(read).Colors != p.Colors || read.Light != made.Light {
			t.Fatalf("after a file: %v %v, %v", read.Light, made.Light, err)
		}
	}
}

func TestOrder(t *testing.T) {
	got := slices.Clone(Order())
	slices.Sort(got)
	for i, s := range got {
		if len(got) != int(SlotCount) || Slot(i) != s || s.String() == "" {
			t.Fatalf("%v", got)
		}
	}
	if Slot(99).String() != "unknown" || BrightRed.String() != "bright red" {
		t.Error("names")
	}
}

func TestLocksAndSeed(t *testing.T) {
	p := Blank(true)
	q := p.With(Cyan, hex("00ffff"))
	if p.Locked[Cyan] || p.Seed != 0 || !q.Locked[Cyan] || q.Colors[Cyan] != hex("00ffff") || q.Seed != Cyan {
		t.Fatalf("%+v\n%+v", p, q)
	}
	q = q.With(Green, hex("00ff00")).With(Yellow, hex("ffff00")).With(Foreground, hex("ffffff")).With(BrightRed, hex("ff0000"))
	if q.Seed != Cyan {
		t.Errorf("the first accent should stay the seed, got %s", q.Seed)
	}
	if q = q.Lock(Cyan, false); q.Seed != Green {
		t.Errorf("seed %s", q.Seed)
	}
	if q = q.Lock(Green, false).Lock(Yellow, false); q.Seed != 0 {
		t.Errorf("seed %s", q.Seed)
	}
}

func TestBlank(t *testing.T) {
	for _, dark := range []bool{true, false} {
		p := Blank(dark)
		if color.IsDark(p.Colors[Background]) != dark || p.Locked != ([SlotCount]bool{}) || len(Check(p)) != 0 || p.Theme("x").Light == dark {
			t.Errorf("dark %v: %+v, %v", dark, p, Check(p))
		}
	}
}

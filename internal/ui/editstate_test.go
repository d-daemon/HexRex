package ui

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/d-daemon/hexrex/internal/builder"
	"github.com/d-daemon/hexrex/internal/theme"
)

func rgb(s string) theme.RGB {
	c, err := theme.ParseHex("#" + s)
	if err != nil {
		panic(err)
	}
	return c
}

func startPalette() builder.Palette {
	p, _, _ := builder.Start(rgb("1a1b26"), []theme.RGB{rgb("7aa2f7")})
	return p
}

// testState has a clock that only moves when told.
func testState(autoFill bool) (*editState, *time.Time) {
	now := time.Unix(1000, 0)
	s := newEditState(startPalette(), autoFill)
	s.clock = func() time.Time { return now }
	return s, &now
}

func TestLockedColorsNeverChangeByThemselves(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	for round := range 200 {
		s, now := testState(round%2 == 0)
		for range 40 {
			before := s.palette
			edited := builder.Slot(-1)
			slot := builder.Slot(r.IntN(int(builder.SlotCount)))
			switch r.IntN(7) {
			case 0:
				edited = slot
				s.set(slot, theme.RGB{R: uint8(r.IntN(256)), G: uint8(r.IntN(256)), B: uint8(r.IntN(256))})
			case 1:
				edited = slot
				s.adjust(slot, slider(r.IntN(3)), []float64{-.05, .05, 3}[r.IntN(3)])
			case 2:
				edited = slot // giving a color back lets it change
				s.toggleLock(slot)
			case 3:
				s.toggleAutoFill()
			case 4:
				if s.apply(builder.Refill(s.palette), false, false) != nil {
					t.Fatal("a refill touched a locked color")
				}
			case 5:
				s.apply(builder.FixAll(s.palette), false, true) // refused if it needs a locked color
			case 6:
				if s.undo() {
					after := s.palette
					if !s.redo() || s.palette != before {
						t.Fatal("undo and redo didn't give the same palette")
					}
					s.undo()
					if s.palette != after {
						t.Fatal("undoing again gave something else")
					}
					continue
				}
			}
			*now = now.Add(time.Duration(r.IntN(1500)) * time.Millisecond)
			for i := range before.Colors {
				if before.Locked[i] && builder.Slot(i) != edited && s.palette.Colors[i] != before.Colors[i] {
					t.Fatalf("%s changed by itself", builder.Slot(i))
				}
			}
		}
	}
}

func TestUndoRedo(t *testing.T) {
	s, _ := testState(true)
	start := s.version
	s.set(builder.Red, rgb("ff0000"))
	one := s.version
	s.toggleLock(builder.Red)
	s.toggleAutoFill()
	last := s.version
	for s.undo() {
	}
	if s.version != start || len(s.future) != 3 {
		t.Error("undo didn't get back to the start")
	}
	s.redo()
	if s.version != one {
		t.Error("redo")
	}
	for s.redo() {
	}
	if s.version != last {
		t.Error("redo didn't get to the end")
	}
	s.undo()
	s.set(builder.Green, rgb("00ff00"))
	if s.redo() {
		t.Error("a new change must clear redo")
	}
	if s.set(builder.Green, rgb("00ff00")) {
		t.Error("the same color again isn't a change")
	}
	for i := range maxHistory + 50 {
		s.set(builder.Blue, theme.RGB{R: uint8(i), G: uint8(i / 256), B: 1})
	}
	if len(s.past) != maxHistory {
		t.Errorf("%d steps are kept", len(s.past))
	}
}

func TestHoldingAKeyIsOneStep(t *testing.T) {
	s, now := testState(true)
	start := s.version
	steps := func(want int, what string) {
		t.Helper()
		if len(s.past) != want {
			t.Errorf("%s: %d undo steps, want %d", what, len(s.past), want)
		}
	}
	for range 10 {
		s.adjust(builder.Red, lightness, .01)
		*now = now.Add(700 * time.Millisecond)
	}
	steps(1, "held")
	*now = now.Add(200 * time.Millisecond)
	s.adjust(builder.Red, lightness, .01)
	steps(2, "after a pause")
	s.adjust(builder.Red, hue, 3)
	steps(3, "another slider")
	s.adjust(builder.Green, hue, 3)
	steps(4, "another color")
	s.undo()
	s.undo()
	s.undo()
	s.undo()
	if s.version != start {
		t.Error("four undos should be enough")
	}
	s.adjust(builder.Red, lightness, .01)
	steps(1, "after undo")
}

func TestAdjustingComesBack(t *testing.T) {
	r := rand.New(rand.NewPCG(2, 2))
	for range 300 {
		s, _ := testState(false)
		c := theme.RGB{R: uint8(r.IntN(256)), G: uint8(r.IntN(256)), B: uint8(r.IntN(256))}
		s.set(builder.Red, c)
		for _, move := range []struct {
			which slider
			by    float64
		}{{lightness, .01}, {lightness, -.05}, {strength, .01}, {strength, -.01}, {strength, .05}, {hue, 3}, {hue, -15}} {
			moved := 0
			for moved < 60 && s.adjust(builder.Red, move.which, move.by) {
				moved++
			}
			for range moved {
				if !s.adjust(builder.Red, move.which, -move.by) {
					t.Fatalf("%s: %+v can't go back", c.Hex(), move)
				}
			}
			if got := s.palette.Colors[builder.Red]; got != c {
				t.Fatalf("%s: %+v, %d steps there and back gave %s", c.Hex(), move, moved, got.Hex())
			}
		}
	}
}

func TestGrayKeepsItsHue(t *testing.T) {
	s, _ := testState(false)
	s.set(builder.Red, rgb("cc4444"))
	before := s.exactOf(builder.Red).H
	for s.adjust(builder.Red, strength, -.05) {
	}
	c := s.palette.Colors[builder.Red]
	if c.R != c.G || c.G != c.B {
		t.Fatalf("%s isn't gray", c.Hex())
	}
	s.exactOf(builder.Green) // looking elsewhere forgets the exact color
	for range 3 {
		s.adjust(builder.Red, strength, .05)
	}
	if got := s.exactOf(builder.Red).H; got < before-1 || got > before+1 {
		t.Errorf("the hue went from %.1f to %.1f", before, got)
	}
}

func TestAutoFill(t *testing.T) {
	s, _ := testState(false)
	before := s.palette
	s.set(builder.Blue, rgb("ff9e64"))
	before.Colors[builder.Blue] = rgb("ff9e64")
	if s.palette.Colors != before.Colors {
		t.Error("with auto-fill off, only one color may change")
	}
	s.toggleAutoFill()
	if want, _ := builder.Fill(s.palette); s.palette != want || s.palette.Colors == before.Colors {
		t.Error("turning auto-fill on should fill")
	}
	s.set(builder.Background, rgb("fafafa"))
	if want, _ := builder.Fill(s.palette); s.palette != want || !s.palette.Theme("x").Light {
		t.Error("the other colors should follow the background")
	}
}

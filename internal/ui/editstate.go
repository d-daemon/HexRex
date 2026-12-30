package ui

import (
	"math"
	"time"

	"github.com/d-daemon/hexrex/internal/builder"
	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/theme"
)

const ( // our own judgment
	maxHistory = 200
	groupTime  = 800 * time.Millisecond // one held key is one undo step
	grayChroma = 0.03                   // below this, a hue is only noise
)

type version struct {
	palette  builder.Palette
	autoFill bool
}

// slider is one of the three values that keys adjust.
type slider int

const (
	lightness slider = iota
	strength
	hue
	sliderCount
)

// editState is the theme being edited, and its history. It draws nothing.
type editState struct {
	version
	past, future []version

	clock     func() time.Time
	groupSlot builder.Slot
	group     slider
	grouped   time.Time // zero if the last change can't be continued

	// The exact color of one slot. Going back and forth in rounded colors
	// would drift.
	exact     color.LCH
	exactSlot builder.Slot
	exactRGB  theme.RGB
	hasExact  bool
	lastHue   float64 // for colors that turn gray
}

func newEditState(p builder.Palette, autoFill bool) *editState {
	return &editState{version: version{p, autoFill}, clock: time.Now}
}

// commit makes a change, which undo can take back. It reports whether anything
// is different.
func (s *editState) commit(next version) bool {
	if next == s.version {
		return false
	}
	s.past = append(s.past, s.version)
	if len(s.past) > maxHistory {
		s.past = s.past[1:]
	}
	s.version, s.future, s.grouped = next, nil, time.Time{}
	return true
}

func (s *editState) filled(p builder.Palette) builder.Palette {
	if s.autoFill {
		p, _ = builder.Fill(p)
	}
	return p
}

// set gives a slot a color, and marks it as the user's.
func (s *editState) set(slot builder.Slot, c theme.RGB) bool {
	s.hasExact = false
	return s.commit(version{s.filled(s.palette.With(slot, c)), s.autoFill})
}

// exactOf is the unrounded color of a slot.
func (s *editState) exactOf(slot builder.Slot) color.LCH {
	now := s.palette.Colors[slot]
	if !s.hasExact || s.exactSlot != slot || s.exactRGB != now {
		s.exact, s.exactSlot, s.exactRGB, s.hasExact = color.ToLCH(now), slot, now, true
		if s.exact.C < grayChroma && s.lastHue != 0 {
			s.exact.H = s.lastHue
		}
	}
	return s.exact
}

func shown(c color.LCH) theme.RGB {
	c.C = max(0, c.C)
	return c.RGB()
}

// adjust moves one slider. A value may pass its limit by one step at most, so
// that the same number of steps back gives the same color again.
func (s *editState) adjust(slot builder.Slot, which slider, by float64) bool {
	c := s.exactOf(slot)
	if c.C >= grayChroma {
		s.lastHue = c.H
	}
	switch which {
	case lightness:
		if by > 0 && c.L >= 1 || by < 0 && c.L <= 0 {
			return false
		}
		c.L += by
	case strength:
		inside := color.LCH{L: min(1, max(0, c.L)), C: max(0, c.C), H: c.H}.InGamut()
		if by > 0 && !inside || by < 0 && c.C <= 0 {
			return false
		}
		c.C += by
	case hue:
		c.H = math.Mod(c.H+by+360, 360)
		s.lastHue = c.H
	}
	rgb := shown(c)
	next := version{s.filled(s.palette.With(slot, rgb)), s.autoFill}
	now := s.clock()
	if !s.grouped.IsZero() && s.groupSlot == slot && s.group == which && now.Sub(s.grouped) < groupTime {
		s.version = next
	} else {
		s.commit(next) // the color may not change visibly yet
	}
	s.groupSlot, s.group, s.grouped = slot, which, now
	s.exact, s.exactSlot, s.exactRGB, s.hasExact = c, slot, rgb, true
	return true
}

// toggleLock marks a color as the user's, or gives it back.
func (s *editState) toggleLock(slot builder.Slot) bool {
	return s.commit(version{s.filled(s.palette.Lock(slot, !s.palette.Locked[slot])), s.autoFill})
}

func (s *editState) toggleAutoFill() {
	on := !s.autoFill
	p := s.palette
	if on {
		p, _ = builder.Fill(p)
	}
	s.commit(version{p, on})
}

// refilled is the palette with new colors wherever the user didn't pick one.
func (s *editState) refilled() builder.Fix {
	p, _ := builder.Fill(s.palette)
	f := builder.Fix{Solved: true}
	for _, slot := range builder.Order() {
		if p.Colors[slot] != s.palette.Colors[slot] {
			f.Changes = append(f.Changes, builder.Change{Slot: slot, Old: s.palette.Colors[slot], New: p.Colors[slot]})
		}
	}
	return f
}

// apply makes the changes of a fix as one step. With keep, they count as the
// user's from now on, or else the next refill would undo them.
func (s *editState) apply(f builder.Fix, allowLocked, keep bool) error {
	p, err := builder.Apply(s.palette, f, allowLocked)
	if err != nil {
		return err
	}
	if keep {
		for _, c := range f.Changes {
			p = p.Lock(c.Slot, true)
		}
	}
	s.commit(version{p, s.autoFill})
	return nil
}

func (s *editState) step(from, to *[]version) bool {
	if len(*from) == 0 {
		return false
	}
	last := len(*from) - 1
	*to = append(*to, s.version)
	s.version, *from = (*from)[last], (*from)[:last]
	s.grouped, s.hasExact = time.Time{}, false
	return true
}

func (s *editState) undo() bool { return s.step(&s.past, &s.future) }
func (s *editState) redo() bool { return s.step(&s.future, &s.past) }

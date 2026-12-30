package builder

import (
	"errors"

	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/theme"
)

// Why Apply can refuse a fix.
var (
	ErrLocked = errors.New("fix changes a color you picked")
	ErrStale  = errors.New("colors changed since this fix was made")
)

// Change is one color that a fix would change.
type Change struct {
	Slot     Slot
	Old, New theme.RGB
	Locked   bool // the user picked the old one
}

// Fix is a proposal. Nothing changes until Apply.
type Fix struct {
	Changes []Change
	Solved  bool // false if this only improves things
}

// TouchesLocked reports whether the fix changes a color the user picked.
func (f Fix) TouchesLocked() bool {
	for _, c := range f.Changes {
		if c.Locked {
			return true
		}
	}
	return false
}

// between lists what changed from one palette to another.
func between(old, now Palette, solved bool) Fix {
	f := Fix{Solved: solved}
	for _, s := range Order() {
		if old.Colors[s] != now.Colors[s] {
			f.Changes = append(f.Changes, Change{s, old.Colors[s], now.Colors[s], old.Locked[s]})
		}
	}
	return f
}

// Refill offers new colors wherever the user didn't pick one.
func Refill(p Palette) Fix {
	now, _ := Fill(p)
	return between(p, now, true)
}

// FixOne proposes a fix for one warning. A mid-tone background has none, since
// a new background changes everything. See BackgroundOffers.
func FixOne(p Palette, w Warning) Fix {
	switch w.Kind {
	case LowContrast:
		now, solved := fixContrast(p, w.Slot)
		return between(p, now, solved)
	case RedGreen:
		now, solved := fixRedGreen(p)
		return between(p, now, solved)
	}
	return Fix{}
}

// FixAll proposes one fix for every warning, except a mid-tone background.
func FixAll(p Palette) Fix {
	now, solved := p, true
	for _, s := range Order() {
		var ok bool
		now, ok = fixContrast(now, s)
		solved = solved && ok
	}
	now, ok := fixRedGreen(now)
	return between(p, now, solved && ok)
}

// fixContrast moves the lightness of a color away from the background.
func fixContrast(p Palette, s Slot) (Palette, bool) {
	bg := p.Colors[Background]
	warn, _ := limits(s)
	before := theme.Contrast(p.Colors[s], bg)
	if before >= warn {
		return p, true
	}
	c, away := color.ToLCH(p.Colors[s]), color.Away(bg)
	got := color.Reached{}
	if s == Foreground {
		got = color.ReachContrast(c, bg, textGoal, away)
	}
	if !got.OK {
		got = color.ReachContrast(c, bg, warn, away)
	}
	if got.OK || theme.Contrast(got.Color, bg) > before {
		p.Colors[s] = got.Color
	}
	return p, got.OK
}

// fixRedGreen moves green away from the background, or red toward it. It
// changes a color the user picked only if nothing else is enough.
func fixRedGreen(p Palette) (Palette, bool) {
	bg := p.Colors[Background]
	best, bestDistance := p, color.RedGreenDistance(p.Colors[Red], p.Colors[Green])
	if bestDistance >= redGreenLimit {
		return p, true
	}
	step := redGreenStep
	if color.Away(bg) == color.Darker {
		step = -step
	}
	for _, locked := range []bool{false, true} {
		for _, s := range []Slot{Green, Red} {
			if p.Locked[s] != locked {
				continue
			}
			move := step
			if s == Red {
				move = -step
			}
			c := color.ToLCH(p.Colors[s])
			floor := min(accentGoal, theme.Contrast(p.Colors[s], bg))
			for range redGreenTries {
				c.L += move
				try := p
				try.Colors[s] = c.RGB()
				if c.L < 0 || c.L > 1 || theme.Contrast(try.Colors[s], bg) < floor {
					break
				}
				if d := color.RedGreenDistance(try.Colors[Red], try.Colors[Green]); d > bestDistance {
					best, bestDistance = try, d
				}
				if bestDistance >= redGreenGoal {
					return best, true
				}
			}
		}
		if bestDistance >= redGreenLimit {
			return best, true
		}
	}
	return best, false
}

// Apply makes the changes of a fix. Locks stay as they are.
func Apply(p Palette, f Fix, allowLocked bool) (Palette, error) {
	out := p
	for _, c := range f.Changes {
		if c.Slot < 0 || c.Slot >= SlotCount || p.Colors[c.Slot] != c.Old {
			return p, ErrStale
		}
		if (c.Locked || p.Locked[c.Slot]) && !allowLocked {
			return p, ErrLocked
		}
		out.Colors[c.Slot] = c.New
	}
	return out, nil
}

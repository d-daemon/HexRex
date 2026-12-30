package builder

import (
	"cmp"
	"math"
	"slices"

	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	backgroundWeight = 4    // our own judgment, from the prototype
	familyDistance   = 0.03 // themes closer than this are versions of one theme
)

// Index finds built-in themes that resemble a palette.
type Index struct{ entries []indexed }

type indexed struct {
	theme theme.Theme
	light bool
	labs  [SlotCount]color.Lab
}

// NewIndex uses only built-in themes, because the licenses of others may be
// unknown.
func NewIndex(themes []theme.Theme) *Index {
	ix := &Index{}
	for _, t := range themes {
		if t.Origin != theme.Builtin {
			continue
		}
		e := indexed{theme: t, light: t.Light}
		for s, c := range FromTheme(t).Colors {
			e.labs[s] = color.ToLab(c)
		}
		ix.entries = append(ix.entries, e)
	}
	return ix
}

func squared(a, b color.Lab) float64 {
	l, x, y := a.L-b.L, a.A-b.A, a.B-b.B
	return float64(l*l) + float64(x*x) + float64(y*y)
}

// family is the mean distance over the background, text and terminal colors.
func (e *indexed) family(o *indexed) float64 {
	sum := 0.0
	for s := Black; s <= Foreground; s++ {
		sum += math.Sqrt(squared(e.labs[s], o.labs[s]))
	}
	return sum / float64(Foreground+1)
}

// Match is a similar theme. A lower score is closer.
type Match struct {
	Theme theme.Theme
	Score float64
}

// Similar returns up to n themes, the closest first. It compares the
// background and the locked accents.
func (ix *Index) Similar(p Palette, n int) []Match {
	type scored struct {
		*indexed
		score float64
	}
	light := !color.IsDark(p.Colors[Background])
	bg := color.ToLab(p.Colors[Background])
	var all []scored
	for i := range ix.entries {
		e := &ix.entries[i]
		if e.light != light {
			continue
		}
		score := backgroundWeight * squared(bg, e.labs[Background])
		for s := Red; s <= Cyan; s++ {
			if p.Locked[s] {
				score += squared(color.ToLab(p.Colors[s]), e.labs[s])
			}
		}
		all = append(all, scored{e, score})
	}
	rank := func(t *theme.Theme) int {
		if t.Rank == 0 {
			return math.MaxInt
		}
		return t.Rank
	}
	slices.SortFunc(all, func(a, b scored) int {
		return cmp.Or(cmp.Compare(a.score, b.score), cmp.Compare(rank(&a.theme), rank(&b.theme)), cmp.Compare(a.theme.ID, b.theme.ID))
	})
	var kept []scored
	var out []Match
	for _, e := range all {
		if len(out) >= n {
			break
		}
		if !slices.ContainsFunc(kept, func(k scored) bool { return e.family(k.indexed) < familyDistance }) {
			kept, out = append(kept, e), append(out, Match{e.theme, e.score})
		}
	}
	return out
}

package catalog

import (
	"sort"
	"strings"
	"unicode"

	"github.com/d-daemon/hexrex/internal/theme"
)

type Tone int

const (
	AnyTone Tone = iota
	LightOnly
	DarkOnly
)

type Filter struct {
	Tone    Tone
	Popular bool
}

func (f Filter) allows(t theme.Theme) bool {
	if f.Popular && t.Rank == 0 {
		return false
	}
	return f.Tone == AnyTone || (f.Tone == LightOnly) == t.Light
}

func (c *Catalog) Search(query string, f Filter) []theme.Theme {
	return Match(c.filter(f.allows), query)
}

func Match(themes []theme.Theme, query string) []theme.Theme {
	q := searchText(query)
	words := strings.Fields(q)
	if len(words) == 0 {
		return themes
	}
	score := map[string]int{}
	matches := func(t theme.Theme) bool {
		name := searchText(t.Name)
		text := name + "\n" + searchText(t.Author)
		for _, w := range words {
			if !strings.Contains(text, w) {
				return false
			}
		}
		switch {
		case name == q:
			score[t.ID] = 0
		case strings.HasPrefix(name, q):
			score[t.ID] = 1
		case strings.Contains(name, " "+q):
			score[t.ID] = 2
		default:
			score[t.ID] = 3
		}
		return true
	}
	out := make([]theme.Theme, 0, len(themes))
	for _, t := range themes {
		if matches(t) {
			out = append(out, t)
		}
	}
	// A stable sort keeps the list's own order for ties.
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if score[a.ID] != score[b.ID] {
			return score[a.ID] < score[b.ID]
		}
		if (a.Rank > 0) != (b.Rank > 0) {
			return a.Rank > 0
		}
		return a.Rank < b.Rank
	})
	return out
}

func searchText(s string) string {
	return strings.Join(strings.FieldsFunc(fold(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	}), " ")
}

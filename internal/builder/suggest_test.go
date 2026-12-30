package builder

import (
	"math/rand/v2"
	"testing"

	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/theme"
)

func TestSuggest(t *testing.T) {
	ix := realIndex(t)
	r := rand.New(rand.NewPCG(5, 5))
	themed, kinds := 0, map[SuggestionKind]bool{}
	for i := range 1000 {
		dark := i%3 != 0
		accents := []theme.RGB{randomAccent(r, dark), randomAccent(r, dark)}[:1+i%2]
		p, _, _ := Start(randomBG(r, dark), accents)
		// Every slot gets about 180 of the 1,000 backgrounds. All of them would be slow.
		for s := Slot(i % 5); s < SlotCount; s += 5 {
			got := ix.Suggest(p, s)
			if len(got) < minSuggestions || len(got) > maxSuggestions {
				t.Errorf("%s on %s, accents %v: %d suggestions", s, p.Colors[Background].Hex(), accents, len(got))
			}
			filled, _ := Fill(p.Lock(s, false))
			if got[0].Kind != Generated || got[0].Color != filled.Colors[s] {
				t.Errorf("%s: the first is %+v", s, got[0])
			}
			likes := 0
			for a, x := range got {
				kinds[x.Kind] = true
				if x.Label() == "" || (x.Kind == LikeTheme) != (x.ThemeName != "" && x.ThemeID != "") {
					t.Errorf("%+v", x)
				}
				if x.Kind == LikeTheme {
					likes++
				}
				goal, _ := limits(s)
				if c := theme.Contrast(x.Color, p.Colors[Background]); c < goal {
					t.Errorf("%s: %s has a contrast of %.2f", s, x.Label(), c)
				}
				for _, y := range got[a+1:] {
					if color.Distance(x.Color, y.Color) < 0.02 {
						t.Errorf("%s: %s and %s look the same", s, x.Label(), y.Label())
					}
				}
			}
			if likes > suggestedThemes {
				t.Errorf("%d theme colors", likes)
			}
			if likes > 0 {
				themed++
			}
		}
	}
	if themed < 2000 || len(kinds) != int(LikeTheme)+1 {
		t.Errorf("theme colors in %d lists, kinds %v", themed, kinds)
	}
}

func TestSuggestHard(t *testing.T) { // must not panic or repeat itself
	ix := realIndex(t)
	r := rand.New(rand.NewPCG(6, 6))
	for range 100 {
		p := wild(r)
		for s := range SlotCount {
			if got := ix.Suggest(p, s); len(got) == 0 || len(got) > maxSuggestions {
				t.Errorf("%s: %d suggestions", s, len(got))
			}
		}
	}
	empty := NewIndex(nil)
	for _, p := range []Palette{Blank(true), Blank(false)} {
		for s := range SlotCount {
			if got := empty.Suggest(p, s); len(got) < minSuggestions {
				t.Errorf("%s without themes or accents: %d suggestions", s, len(got))
			}
		}
	}
}

func TestThemeNamesAreCleaned(t *testing.T) {
	x := sample("x", "1a1b26", "ff9e64")
	x.Name = "Bad\x1b]11;red\x07 Name"
	p, _, _ := Start(hex("1a1b26"), []theme.RGB{hex("7aa2f7")})
	found := false
	for _, s := range NewIndex([]theme.Theme{x}).Suggest(p, Red) {
		if s.Kind == LikeTheme {
			found = true
			if s.ThemeName != theme.CleanText(x.Name) || s.Label() != "like "+theme.CleanText(x.Name) {
				t.Errorf("%q", s.Label())
			}
		}
	}
	if !found {
		t.Error("no theme color")
	}
}

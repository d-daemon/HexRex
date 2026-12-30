package builder

import (
	"math"
	"slices"

	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	minSuggestions  = 6
	maxSuggestions  = 8
	reservedThemes  = 2
	suggestedThemes = 3
	tooClose        = 0.02 // just noticeable, says CSS Color 4
	maxThemeMove    = 0.10 // more than this, and it isn't that theme's color
	tintChroma      = 0.03
)

// SuggestionKind says where a suggestion comes from.
type SuggestionKind int

// The kinds.
const (
	Generated SuggestionKind = iota
	Typical
	Softer
	Stronger
	HueDown
	HueUp
	FromTint
	LighterShade
	DarkerShade
	LikeTheme
)

// Suggestion is one color to choose.
type Suggestion struct {
	Color              theme.RGB
	Kind               SuggestionKind
	ThemeID, ThemeName string // LikeTheme only
}

// Label is a short description, such as "softer" or "like Nord".
func (s Suggestion) Label() string {
	if s.Kind == LikeTheme {
		return "like " + theme.CleanText(s.ThemeName)
	}
	names := []string{"suggested", "typical", "softer", "stronger", "hue −12°", "hue +12°", "tinted with your accent", "lighter", "darker"}
	if s.Kind < 0 || int(s.Kind) >= len(names) {
		return ""
	}
	return names[s.Kind]
}

// goal is the contrast that a slot's suggestions must reach, or 0.
func goal(s Slot) float64 {
	switch {
	case s == Foreground:
		return textLimit
	case s.normal(), s.bright(), s == BrightBlack:
		return accentGoal
	case s == Cursor:
		return cursorGoal
	}
	return 0
}

// Suggest offers different colors for one slot, the generated one first.
func (ix *Index) Suggest(p Palette, s Slot) []Suggestion {
	p, report := Fill(p.Lock(s, false))
	typ, bg := typicalFor(report.Dark), p.Colors[Background]
	b, base := color.ToLCH(bg), color.ToLCH(p.Colors[s])
	first := Suggestion{Color: p.Colors[s], Kind: Generated}

	// push moves a color to the slot's contrast goal, and says how far.
	push := func(c color.LCH) (theme.RGB, float64) {
		if goal(s) == 0 {
			return c.RGB(), 0
		}
		got := color.ReachContrast(c, bg, goal(s), color.Away(bg))
		return got.Color, math.Abs(got.L - c.L)
	}
	distinct := func(have []Suggestion, c theme.RGB) bool {
		return !slices.ContainsFunc(have, func(h Suggestion) bool { return color.Distance(h.Color, c) < tooClose })
	}

	own := []Suggestion{first}
	add := func(kind SuggestionKind, c color.LCH) {
		if rgb, _ := push(c); distinct(own, rgb) {
			own = append(own, Suggestion{Color: rgb, Kind: kind})
		}
	}
	change := func(l, c, h float64) color.LCH { return color.LCH{L: base.L + l, C: base.C * c, H: base.H + h} }
	if s.normal() || s.bright() {
		usual := typ.accents[s%8]
		if s.bright() {
			usual.L += typ.brightAdd
		}
		add(Typical, usual)
		add(Softer, change(0, .7, 0))
		add(Stronger, change(0, 1.3, 0))
		add(HueDown, change(0, 1, -12))
		add(HueUp, change(0, 1, 12))
	} else {
		if usual, ok := map[Slot]color.LCH{Background: typ.background, Foreground: typ.text, BrightBlack: typ.comments}[s]; ok {
			usual.H = b.H
			add(Typical, usual)
		}
		add(Softer, change(0, .5, 0))
		add(Stronger, change(0, 2, 0))
		if p.Seed.normal() {
			add(FromTint, color.LCH{L: base.L, C: max(tintChroma, base.C), H: color.ToLCH(p.Colors[p.Seed]).H})
		}
		add(LighterShade, change(.04, 1, 0))
		add(DarkerShade, change(-.04, 1, 0))
	}

	// Theme colors go last, but always get two places if two are different.
	var likes []Suggestion
	for _, m := range ix.Similar(p, suggestedThemes) {
		rgb, moved := push(color.ToLCH(FromTheme(m.Theme).Colors[s]))
		if moved <= maxThemeMove {
			likes = append(likes, Suggestion{rgb, LikeTheme, m.Theme.ID, theme.CleanText(m.Theme.Name)})
		}
	}
	combine := func(room int) (all []Suggestion, themes int) {
		all = slices.Clone(own[:min(len(own), maxSuggestions-room)])
		for _, l := range likes {
			if len(all) < maxSuggestions && distinct(all, l.Color) {
				all = append(all, l)
				themes++
			}
		}
		return all, themes
	}
	out, themes := combine(reservedThemes)
	for room := reservedThemes; themes < room; {
		room = themes // give back the places that weren't needed
		out, themes = combine(room)
	}

	for i := 1; len(out) < minSuggestions && i <= 8; i++ {
		for _, x := range []struct {
			kind SuggestionKind
			l    float64
		}{{LighterShade, .05}, {DarkerShade, -.05}} {
			if rgb, _ := push(change(x.l*float64(i), 1, 0)); len(out) < minSuggestions && distinct(out, rgb) {
				out = append(out, Suggestion{Color: rgb, Kind: x.kind})
			}
		}
	}
	return out
}

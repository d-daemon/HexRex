package builder

import (
	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/theme"
)

const redGreenLimit = 0.05

type WarningKind int

const (
	LowContrast WarningKind = iota
	RedGreen
	MidTone
)

// Two equal warnings are ==, so it can be a map key.
type Warning struct {
	Kind              WarningKind
	Strong            bool
	Slot              Slot
	Other             Slot
	Color, OtherColor theme.RGB
	Value, Limit      float64
}

func limits(s Slot) (warn, strong float64) {
	switch {
	case s == Foreground:
		return textLimit, 4.5
	case s.normal(), s.bright(), s == BrightBlack:
		return accentGoal, 3
	case s == Cursor:
		return cursorGoal, 0
	}
	return 0, 0
}

func Check(p Palette) []Warning {
	bg := p.Colors[Background]
	var first, strong, rest []Warning
	if IsMidTone(bg) {
		first = append(first, Warning{Kind: MidTone, Slot: Background, Other: Background, Color: bg, OtherColor: bg, Value: theme.Luminance(bg)})
	}
	for _, s := range Order() {
		warn, bad := limits(s)
		value := theme.Contrast(p.Colors[s], bg)
		if value >= warn {
			continue
		}
		w := Warning{Kind: LowContrast, Strong: value < bad, Slot: s, Other: Background, Color: p.Colors[s], OtherColor: bg, Value: value, Limit: warn}
		if w.Strong {
			strong = append(strong, w)
		} else {
			rest = append(rest, w)
		}
	}
	if d := color.RedGreenDistance(p.Colors[Red], p.Colors[Green]); d < redGreenLimit {
		rest = append(rest, Warning{Kind: RedGreen, Slot: Red, Other: Green, Color: p.Colors[Red], OtherColor: p.Colors[Green], Value: d, Limit: redGreenLimit})
	}
	return append(append(first, strong...), rest...)
}

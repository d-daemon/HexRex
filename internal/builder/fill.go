package builder

import (
	"errors"
	"math"

	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/theme"
)

// Contrast targets. The levels come from WCAG 2. Using them for these roles
// is our own judgment.
const (
	textGoal   = 10.0
	textLimit  = 7.0
	accentGoal = 4.5
	cursorGoal = 3.0
)

const (
	redGreenGoal  = 0.08
	redGreenStep  = 0.006
	redGreenTries = 60
	lightGoal     = 0.055 // on light backgrounds, where more would cost too much color
	redTurns      = 4     // degrees, on light backgrounds
	greenTurns    = 12
	darkestAccent = .38  // on light backgrounds, so that a color doesn't look black
	grayLimit     = 0.03 // below this chroma, a hue is only noise
)

// typical has the medians of the 1,329 themes in iTerm2-Color-Schemes.
type typical struct {
	accents              [Cyan + 1]color.LCH
	background, text     color.LCH // without a hue
	comments             color.LCH
	textStart, brightAdd float64
	lift, maxRatio       float64 // our own judgment: extra lightness, and how vivid filling may get
}

var (
	typicalDark = typical{
		accents: [Cyan + 1]color.LCH{Red: {L: .69, C: .150, H: 24}, Green: {L: .78, C: .123, H: 142}, Yellow: {L: .83, C: .121, H: 87},
			Blue: {L: .72, C: .101, H: 249}, Magenta: {L: .73, C: .117, H: 326}, Cyan: {L: .78, C: .091, H: 196}},
		background: color.LCH{L: .23, C: .019}, text: color.LCH{L: .91, C: .015}, comments: color.LCH{L: .56, C: .014},
		textStart: .88, brightAdd: .06, maxRatio: 1.3,
	}
	typicalLight = typical{
		accents: [Cyan + 1]color.LCH{Red: {L: .50, C: .157, H: 22}, Green: {L: .49, C: .108, H: 145}, Yellow: {L: .50, C: .100, H: 76},
			Blue: {L: .48, C: .124, H: 254}, Magenta: {L: .49, C: .136, H: 327}, Cyan: {L: .50, C: .082, H: 205}},
		background: color.LCH{L: .96, C: .011}, text: color.LCH{L: .30, C: .013}, comments: color.LCH{L: .47, C: .013},
		textStart: .32, brightAdd: -.05, lift: .10, maxRatio: 1.7,
	}
)

func typicalFor(dark bool) *typical {
	if dark {
		return &typicalDark
	}
	return &typicalLight
}

// Report says how filling went.
type Report struct {
	Dark          bool
	MidTone       bool
	ContrastOK    bool // every generated normal accent reached 4.5
	RedGreenSteps int
}

// Start makes a palette from a background and one or two accents.
func Start(bg theme.RGB, accents []theme.RGB) (Palette, Report, error) {
	if len(accents) < 1 || len(accents) > 2 {
		return Palette{}, Report{}, errors.New("pick one or two accent colors")
	}
	p := Palette{}.With(Background, bg)
	typ := typicalFor(color.IsDark(bg))
	for _, a := range accents {
		p = p.With(p.place(a, typ), a)
	}
	p, r := Fill(p)
	return p, r, nil
}

// place finds the free normal slot that suits an accent best.
func (p Palette) place(a theme.RGB, typ *typical) Slot {
	c := color.ToLCH(a)
	if c.C < grayLimit {
		for _, s := range []Slot{Blue, Magenta, Cyan, Green, Yellow, Red} {
			if !p.Locked[s] {
				return s
			}
		}
	}
	best, distance := Red, math.Inf(1)
	for s := Red; s <= Cyan; s++ {
		if d := math.Abs(color.HueDelta(c.H, typ.accents[s].H)); !p.Locked[s] && d < distance {
			best, distance = s, d
		}
	}
	return best
}

// Fill generates every color that isn't locked, except the background. The
// result depends only on the background and the locked colors.
func Fill(p Palette) (Palette, Report) {
	bg := p.Colors[Background]
	b := color.ToLCH(bg)
	r := Report{Dark: color.IsDark(bg), MidTone: IsMidTone(bg), ContrastOK: true}
	typ, away := typicalFor(r.Dark), color.Away(bg)
	sign := 1.0
	if away == color.Darker {
		sign = -1
	}
	set := func(s Slot, c theme.RGB) {
		if !p.Locked[s] {
			p.Colors[s] = c
		}
	}

	// 1. How the user's accents differ from typical ones.
	ratio, shift, n := 0.0, 0.0, 0.0
	for s := Red; s <= Cyan; s++ {
		if p.Locked[s] {
			c := color.ToLCH(p.Colors[s])
			ratio += c.C / typ.accents[s].C
			shift += c.L - typ.accents[s].L
			n++
		}
	}
	if n > 0 {
		ratio, shift = min(typ.maxRatio, max(.4, ratio/n)), min(.06, max(-.06, shift/n))
	} else {
		ratio = 1
	}

	// 2. Normal accents.
	seed, hasSeed := color.LCH{}, p.Seed.normal() && p.Locked[p.Seed]
	if hasSeed {
		seed = color.ToLCH(p.Colors[p.Seed])
	}
	var work [Cyan + 1]color.LCH // unrounded, for steps 3 and 5
	for s := Red; s <= Cyan; s++ {
		if p.Locked[s] {
			work[s] = color.ToLCH(p.Colors[s])
			continue
		}
		c := typ.accents[s]
		c.L += shift + typ.lift
		c.C *= ratio
		if hasSeed && seed.C >= grayLimit {
			x := color.HueDelta(seed.H, c.H)
			c.H += math.Copysign(min(math.Abs(x)/2, 8), x)
		}
		got := color.ReachContrast(c, bg, accentGoal, away)
		p.Colors[s], c.L = got.Color, got.L
		work[s] = c
		r.ContrastOK = r.ContrastOK && got.OK
	}

	// 3. Move red and green apart for people who can't tell them apart by hue.
	if r.Dark {
		r.RedGreenSteps = p.partOnDark(&work)
	} else {
		r.RedGreenSteps = p.partOnLight(&work)
	}

	// 4. Text and comments.
	text := color.LCH{L: typ.textStart, C: min(.02, b.C), H: b.H}
	got := color.ReachContrast(text, bg, textGoal, away)
	if !got.OK {
		got = color.ReachContrast(text, bg, textLimit, away)
	}
	set(Foreground, got.Color)
	set(BrightBlack, color.ReachContrast(color.LCH{L: b.L, C: min(.03, b.C), H: b.H}, bg, accentGoal, away).Color)

	// 5. Bright accents.
	for s := Red; s <= Cyan; s++ {
		c := work[s]
		c.L += typ.brightAdd
		set(s+8, color.ReachContrast(c, bg, accentGoal, away).Color)
	}

	// 6. The rest. The prototype didn't have these, so they're our judgment.
	fg := p.Colors[Foreground]
	if r.Dark {
		set(Black, bg)
		set(White, moveL(fg, -.08))
		set(BrightWhite, fg)
	} else {
		set(Black, fg)
		set(White, moveL(bg, -.06))
		set(BrightWhite, bg)
	}
	set(SelectionFG, fg)
	set(Cursor, fg)
	selection := color.LCH{C: min(.04, b.C), H: b.H}
	if hasSeed {
		set(Cursor, color.ReachContrast(seed, bg, cursorGoal, away).Color)
		selection = color.LCH{C: min(.04, seed.C), H: seed.H}
	}
	under := bg
	if color.Contrast(fg, p.Colors[Cursor]) > color.Contrast(bg, p.Colors[Cursor]) {
		under = fg
	}
	set(CursorText, under)
	for move := 12; move >= 4; move-- {
		selection.L = b.L + sign*float64(move)/100
		c := selection.RGB()
		if set(SelectionBG, c); color.Contrast(p.Colors[SelectionFG], c) >= accentGoal {
			break
		}
	}
	return p, r
}

// partOnDark makes green lighter, or red darker, and counts the rounds.
func (p *Palette) partOnDark(work *[Cyan + 1]color.LCH) (rounds int) {
	bg := p.Colors[Background]
	for rounds < redGreenTries && color.RedGreenDistance(p.Colors[Red], p.Colors[Green]) < redGreenGoal {
		rounds++ // also counts a round that can't do anything
		s, step := Green, redGreenStep
		if p.Locked[Green] {
			s, step = Red, -step
		}
		if p.Locked[s] {
			break
		}
		// A rejected move stays in work, as in the prototype.
		work[s].L += step
		c := work[s].RGB()
		if color.Contrast(c, bg) < accentGoal || work[s].L <= .05 || work[s].L >= .97 {
			break
		}
		p.Colors[s] = c
	}
	return rounds
}

// partOnLight turns red toward pink and green toward teal, and makes red
// darker. A dark red still looks red, but a dark green looks black. So green
// gets darker only if the user picked the red.
func (p *Palette) partOnLight(work *[Cyan + 1]color.LCH) (rounds int) {
	bg := p.Colors[Background]
	darker := Red
	if p.Locked[Red] {
		darker = Green
	}
	try := *work
	best := color.RedGreenDistance(p.Colors[Red], p.Colors[Green])
	for rounds < redGreenTries && best < lightGoal && !(p.Locked[Red] && p.Locked[Green]) {
		rounds++
		if rounds <= redTurns {
			try[Red].H--
		}
		if rounds <= greenTurns {
			try[Green].H++
		} else {
			try[darker].L -= redGreenStep
		}
		if try[darker].L < darkestAccent {
			break
		}
		colors := [2]theme.RGB{p.Colors[Red], p.Colors[Green]}
		for i, s := range []Slot{Red, Green} {
			if !p.Locked[s] {
				got := color.ReachContrast(try[s], bg, accentGoal, color.Darker)
				colors[i], try[s].L = got.Color, got.L
			}
		}
		if d := color.RedGreenDistance(colors[0], colors[1]); d > best {
			best, p.Colors[Red], p.Colors[Green] = d, colors[0], colors[1]
			work[Red], work[Green] = try[Red], try[Green]
		}
	}
	return rounds
}

func moveL(c theme.RGB, by float64) theme.RGB {
	x := color.ToLCH(c)
	x.L += by
	return x.RGB()
}

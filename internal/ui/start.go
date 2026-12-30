package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/d-daemon/hexrex/internal/builder"
	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/mine"
	"github.com/d-daemon/hexrex/internal/theme"
)

const newName = "My Theme"

// newStartMenu offers the ways to make a theme. All of them end in the editor.
func newStartMenu(m *model) overlay {
	b := &box{m: m, title: "New theme"}
	for _, e := range m.deps.Mine.List() {
		if e.Draft { // the newest one
			b.rows = append(b.rows, boxRow{label: "Continue " + e.Name + " (draft)", do: func() (overlay, tea.Cmd) { return m.openEntry(e) }})
			break
		}
	}
	b.rows = append(b.rows,
		boxRow{label: "Pick a few colors. HexRex makes the rest", do: func() (overlay, tea.Cmd) { return m.askBackground(to(b)) }},
		boxRow{label: "Color by color, one after another", do: func() (overlay, tea.Cmd) { return m.askTone(to(b)) }},
		boxRow{label: "Start from a theme you like", do: func() (overlay, tea.Cmd) { return newThemePicker(m, to(b)) }},
	)
	return b
}

// edit opens the editor for a theme in the list.
func (m *model) edit(t theme.Theme) tea.Cmd {
	var cmd tea.Cmd
	m.overlay, cmd = m.editorFor(t)
	return cmd
}

// editorFor edits one of the user's themes, or starts a new one from any other.
func (m *model) editorFor(t theme.Theme) (overlay, tea.Cmd) {
	if e, ok := m.deps.Mine.Get(t.ID); ok {
		return m.openEntry(e)
	}
	name := []rune(theme.CleanText(t.Name))
	e := mine.Entry{ID: mine.NewID(), Name: m.freeName(string(name[:min(len(name), maxName-5)])+" copy", ""), BasedOn: t.Name, Palette: builder.FromTheme(t)}
	if len(t.Extra) > 0 {
		m.note = "This theme sets colors 16 to 255. Yours will use the standard ones."
	}
	ed := newEditor(m, e, &e)
	return ed, ed.show()
}

func (m *model) openEntry(e mine.Entry) (overlay, tea.Cmd) {
	var base *mine.Entry
	if s, ok := m.deps.Mine.Saved(e.ID); ok {
		base = &s
	}
	ed := newEditor(m, e, base)
	return ed, ed.show()
}

func lch(l, c, h float64) theme.RGB { return color.LCH{L: l, C: c, H: h}.RGB() }

func looksWith(bg theme.RGB, accents ...theme.RGB) func() theme.Theme {
	return func() theme.Theme {
		if len(accents) > 0 {
			if p, _, err := builder.Start(bg, accents); err == nil {
				return p.Theme("")
			}
		}
		p, _ := builder.Fill(builder.Palette{}.With(builder.Background, bg))
		return p.Theme("")
	}
}

type namedColor struct {
	name string
	c    theme.RGB
}

// Ready-made choices, in our own judgment. Any color can be typed instead.
var backgrounds = []namedColor{
	{"Dark gray", lch(.23, .003, 250)}, {"Dark blue", lch(.23, .03, 265)}, {"Dark purple", lch(.23, .035, 300)},
	{"Dark green", lch(.23, .025, 165)}, {"Dark brown", lch(.23, .02, 60)}, {"Near black", lch(.16, .008, 265)},
	{"Soft dark blue", lch(.31, .035, 260)},
	{"White", lch(1, 0, 0)}, {"Light gray", lch(.96, .004, 250)}, {"Cream", lch(.97, .025, 90)},
	{"Light blue", lch(.96, .015, 245)}, {"Light pink", lch(.96, .015, 10)}, {"Light green", lch(.96, .02, 150)},
}

func accentChoices(bg theme.RGB) []namedColor {
	l, c := .52, .15
	if color.IsDark(bg) {
		l, c = .75, .13
	}
	return []namedColor{{"Blue", lch(l, c, 262)}, {"Purple", lch(l, c, 300)}, {"Pink", lch(l, c, 350)}, {"Red", lch(l, c, 25)},
		{"Orange", lch(l, c, 55)}, {"Yellow", lch(l, c, 90)}, {"Green", lch(l, c, 145)}, {"Teal", lch(l, c, 190)}}
}

// askColor shows a list of colors, and # for typing one.
func (m *model) askColor(title, text string, colors []namedColor, look func(theme.RGB) func() theme.Theme,
	use func(theme.RGB) (overlay, tea.Cmd), back action) *box {
	b := &box{m: m, title: title, text: says(text), back: back, more: []string{"# type a color"}}
	for _, c := range colors {
		b.rows = append(b.rows, boxRow{label: c.name, swatch: &c.c, look: look(c.c), do: func() (overlay, tea.Cmd) { return use(c.c) }})
	}
	typed := func() (overlay, tea.Cmd) { return colorInput("Type a color", use, b.open), nil }
	b.rows = append(b.rows, boxRow{label: "Type a color…", do: typed})
	b.keys = map[string]action{"#": typed}
	return b
}

func (m *model) askBackground(back action) (overlay, tea.Cmd) {
	var b *box
	b = m.askColor("Background", "Is the theme dark or light? Pick a background.", backgrounds,
		func(c theme.RGB) func() theme.Theme { return looksWith(c) },
		func(c theme.RGB) (overlay, tea.Cmd) {
			if !builder.IsMidTone(c) {
				return m.askAccent(c, nil, b.open)
			}
			return m.midToneBox(c, func(c theme.RGB) (overlay, tea.Cmd) { return m.askAccent(c, nil, b.open) },
				func(c theme.RGB) func() theme.Theme { return looksWith(c) }, b.open).open()
		}, back)
	return b.open()
}

// midToneBox explains a background that no text is easy to read on.
func (m *model) midToneBox(bg theme.RGB, use func(theme.RGB) (overlay, tea.Cmd), look func(theme.RGB) func() theme.Theme, back action) *box {
	darker, lighter := builder.BackgroundOffers(bg)
	b := &box{m: m, title: "Text will be hard to read on this background", back: back,
		text: says("It's between dark and light, so neither black nor white text stands out much.")}
	for _, c := range []namedColor{{"A darker version", darker}, {"A lighter version", lighter}, {"Keep mine", bg}} {
		b.rows = append(b.rows, boxRow{label: c.name, swatch: &c.c, look: look(c.c), do: func() (overlay, tea.Cmd) { return use(c.c) }})
	}
	return b
}

func (m *model) askAccent(bg theme.RGB, first *theme.RGB, back action) (overlay, tea.Cmd) {
	if first == nil {
		var b *box
		b = m.askColor("Main color", "Pick the color that should stand out.", accentChoices(bg),
			func(c theme.RGB) func() theme.Theme { return looksWith(bg, c) },
			func(c theme.RGB) (overlay, tea.Cmd) { return m.askAccent(bg, &c, b.open) }, back)
		return b.open()
	}
	b := m.askColor("Second color", "Optional. Pick another color you like.", accentChoices(bg),
		func(c theme.RGB) func() theme.Theme { return looksWith(bg, *first, c) },
		func(c theme.RGB) (overlay, tea.Cmd) { return m.startFrom(bg, *first, c) }, back)
	b.rows = append([]boxRow{{label: "No second color", look: looksWith(bg, *first),
		do: func() (overlay, tea.Cmd) { return m.startFrom(bg, *first) }}}, b.rows...)
	return b.open()
}

func (m *model) startFrom(bg theme.RGB, accents ...theme.RGB) (overlay, tea.Cmd) {
	p, _, err := builder.Start(bg, accents)
	if err != nil { // can't happen with one or two colors
		m.note = err.Error()
		return newStartMenu(m), nil
	}
	for s := builder.Red; s <= builder.Cyan; s++ {
		if p.Locked[s] && color.ToLCH(p.Colors[s]).C < grayChroma {
			m.note = "Gray has no clear hue, so HexRex used it for " + s.String() + "."
		}
	}
	ed := newEditor(m, mine.Entry{ID: mine.NewID(), Name: m.freeName(newName, ""), Palette: p, AutoFill: true}, nil)
	return ed, ed.changed() // picking the colors was already work
}

func (m *model) askTone(back action) (overlay, tea.Cmd) {
	b := &box{m: m, title: "Color by color", text: says("Dark or light?"), back: back}
	for _, dark := range []bool{true, false} {
		p, _ := builder.Fill(builder.Blank(dark))
		b.rows = append(b.rows, boxRow{label: map[bool]string{true: "Dark", false: "Light"}[dark],
			look: func() theme.Theme { return p.Theme("") },
			do: func() (overlay, tea.Cmd) {
				e := mine.Entry{ID: mine.NewID(), Name: m.freeName(newName, ""), Palette: p, AutoFill: true}
				ed := newEditor(m, e, &e)
				ed.walking, ed.focus, ed.beforeWalk = true, partSliders, b.open
				return ed, ed.show()
			}})
	}
	return b.open()
}

// themePicker is a list of every theme, to start from one.
type themePicker struct {
	m      *model
	query  string
	themes []theme.Theme
	cur    int
	back   action
}

func newThemePicker(m *model, back action) (overlay, tea.Cmd) {
	p := &themePicker{m: m, back: back}
	return p, p.search("")
}

func (p *themePicker) search(q string) tea.Cmd {
	p.query = cleanQuery(q)
	p.themes = append(p.m.ownThemes(p.query, catalog.DarkOnly), p.m.ownThemes(p.query, catalog.LightOnly)...)
	popular, all := p.m.deps.Catalog.Search(p.query, catalog.Filter{Popular: true}), p.m.deps.Catalog.Search(p.query, catalog.Filter{})
	if p.query == "" {
		popular, all = darkFirst(popular), darkFirst(all)
	}
	listed := map[string]bool{}
	for _, list := range [][]theme.Theme{popular, all} {
		for _, t := range list {
			if !listed[t.ID] {
				p.themes, listed[t.ID] = append(p.themes, t), true
			}
		}
	}
	return p.move(0)
}

func (p *themePicker) move(to int) tea.Cmd {
	p.cur = max(0, min(to, len(p.themes)-1))
	if len(p.themes) == 0 {
		return nil
	}
	return p.m.showTheme(p.themes[p.cur])
}

func (p *themePicker) rows() (top, count int) {
	count = max(1, p.m.winH-1-3)
	return max(0, p.cur-count+1), count
}

func (p *themePicker) pick() (overlay, tea.Cmd) {
	if len(p.themes) == 0 {
		return p, nil
	}
	return p.m.editorFor(p.themes[p.cur])
}

func (p *themePicker) Update(msg tea.Msg) (overlay, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		return p, p.search(p.query + msg.Content)
	case tea.MouseWheelMsg:
		if msg.Button == tea.MouseWheelUp {
			return p, p.move(p.cur - 1)
		} else if msg.Button == tea.MouseWheelDown {
			return p, p.move(p.cur + 1)
		}
	case tea.MouseClickMsg:
		top, count := p.rows()
		if at := msg.Y - 3; msg.Button == tea.MouseLeft && at >= 0 && at < count && top+at < len(p.themes) {
			p.cur = top + at
			return p.pick()
		}
	case tea.KeyPressMsg:
		_, count := p.rows()
		switch msg.String() {
		case "esc":
			if p.query != "" {
				return p, p.search("")
			}
			return p.back()
		case "enter":
			return p.pick()
		case "up":
			return p, p.move(p.cur - 1)
		case "down":
			return p, p.move(p.cur + 1)
		case "pgup":
			return p, p.move(p.cur - count)
		case "pgdown":
			return p, p.move(p.cur + count)
		case "backspace":
			q := []rune(p.query)
			return p, p.search(string(q[:max(0, len(q)-1)]))
		default:
			if text := msg.Key().Text; text != "" {
				return p, p.search(p.query + text)
			}
		}
	}
	return p, nil
}

func (p *themePicker) View(w, _ int) string {
	out := []string{" " + style(bold, "Start from a theme"), " / " + p.query + style(reverse, " "), ""}
	if len(p.themes) == 0 {
		out = append(out, " No themes match. Press Esc to clear.")
	}
	top, count := p.rows()
	for i := top; i < min(top+count, len(p.themes)); i++ {
		line := "  " + theme.CleanText(p.themes[i].Name)
		if i == p.cur {
			line = "> " + style(p.m.rowCode(), fit(theme.CleanText(p.themes[i].Name), w-3))
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func (p *themePicker) hints() []string { return []string{"Type to search", "Enter start from it"} }

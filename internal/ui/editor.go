package ui

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/d-daemon/hexrex/internal/builder"
	"github.com/d-daemon/hexrex/internal/color"
	"github.com/d-daemon/hexrex/internal/mine"
	"github.com/d-daemon/hexrex/internal/theme"
)

// part is what the arrow keys act on.
type part int

const (
	partColors part = iota
	partSliders
	partSuggestions
	partWarnings
	partCount
)

const (
	maxStrength = .33 // a little more than any screen color in sRGB has
	big         = 5   // what Shift does to a step
)

var (
	sliderStep  = [sliderCount]float64{.01, .01, 3} // our own judgment, like big
	sliderNames = [sliderCount]string{"Lightness", "Strength", "Hue"}
)

// editor changes one theme. Every change is previewed, and kept as a draft.
type editor struct {
	m      *model
	s      *editState
	entry  mine.Entry  // the colors are in s
	base   *mine.Entry // no draft is needed while nothing differs from this
	opened builder.Palette

	order  []builder.Slot
	cur    int // in order
	focus  part
	slider slider
	sug    int
	warn   int

	walking    bool   // color by color
	beforeWalk action // the question before the first color
	compare    bool

	hidden      map[builder.Warning]bool
	warnings    []builder.Warning
	fixes       map[builder.Warning]builder.Fix
	suggestions []builder.Suggestion
}

func newEditor(m *model, e mine.Entry, base *mine.Entry) *editor {
	if m.index == nil {
		m.index = builder.NewIndex(m.deps.Catalog.All())
	}
	ed := &editor{m: m, s: newEditState(e.Palette, e.AutoFill), entry: e, base: base, opened: e.Palette,
		order: builder.Order(), hidden: map[builder.Warning]bool{}}
	ed.refresh()
	return ed
}

func (e *editor) slot() builder.Slot { return e.order[e.cur] }

// now is the theme as it is in the editor.
func (e *editor) now() mine.Entry {
	out := e.entry
	out.Palette, out.AutoFill = e.s.palette, e.s.autoFill
	return out
}

func (e *editor) show() tea.Cmd { return e.m.showTheme(e.now().Theme()) }

// refresh works out the suggestions and warnings again.
func (e *editor) refresh() {
	e.suggestions = e.m.index.Suggest(e.s.palette, e.slot())
	e.suggestions = e.suggestions[:min(8, len(e.suggestions))]
	e.fixes = map[builder.Warning]builder.Fix{}
	e.warnings = slices.DeleteFunc(builder.Check(e.s.palette), func(w builder.Warning) bool { return e.hidden[w] })
	e.sug = max(0, min(e.sug, len(e.suggestions)-1))
	e.warn = max(0, min(e.warn, len(e.warnings)-1))
}

func (e *editor) fix(w builder.Warning) builder.Fix {
	f, ok := e.fixes[w]
	if !ok {
		f = builder.FixOne(e.s.palette, w)
		e.fixes[w] = f
	}
	return f
}

// changed runs after every change: it previews it and plans a draft.
func (e *editor) changed() tea.Cmd {
	e.compare = false
	e.refresh()
	var show tea.Cmd
	if now := e.now().Theme(); !e.m.showing || !sameTheme(now, e.m.wanted) {
		show = e.show()
	}
	entry := e.now()
	entry.Updated = e.s.clock()
	unchanged := e.base != nil && e.base.Palette == entry.Palette && e.base.AutoFill == entry.AutoFill
	e.m.drafts.set(entry, unchanged)
	e.m.draftSeq++
	return tea.Batch(show, e.m.after(draftDelay, draftMsg{e.m.draftSeq}))
}

// did reports a change, or nothing if there was none.
func (e *editor) did(changed bool) (overlay, tea.Cmd) {
	if !changed {
		return e, nil
	}
	return e, e.changed()
}

// leave writes the draft and returns to the list.
func (e *editor) leave() (overlay, tea.Cmd) {
	return e, func() tea.Msg {
		if err := e.m.drafts.flush(); err != nil {
			return closeOverlayMsg{Note: "Couldn't keep the draft: " + err.Error()}
		}
		if d, ok := e.m.deps.Mine.Get(e.entry.ID); ok && d.Draft {
			return closeOverlayMsg{Note: "Kept as a draft in Mine."}
		}
		return closeOverlayMsg{}
	}
}

func (e *editor) goTo(i int) {
	e.cur, e.sug = max(0, min(i, len(e.order)-1)), 0
	e.refresh()
}

func (e *editor) move(by int) tea.Cmd {
	switch e.focus {
	case partColors:
		e.goTo(e.cur + by)
	case partSliders:
		e.slider = max(0, min(e.slider+slider(by), sliderCount-1))
	case partSuggestions:
		e.sug = max(0, min(e.sug+by, len(e.suggestions)-1))
	case partWarnings:
		e.warn = max(0, min(e.warn+by, len(e.warnings)-1))
	}
	return nil
}

func (e *editor) adjust(which slider, steps float64) (overlay, tea.Cmd) {
	return e.did(e.s.adjust(e.slot(), which, steps*sliderStep[which]))
}

func (e *editor) use(i int) (overlay, tea.Cmd) {
	if i < 0 || i >= len(e.suggestions) {
		return e, nil
	}
	e.sug = i
	return e.did(e.s.set(e.slot(), e.suggestions[i].Color))
}

func (e *editor) Update(msg tea.Msg) (overlay, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.MouseWheelMsg:
		if msg.Button == tea.MouseWheelUp || msg.Button == tea.MouseWheelDown {
			by := 1
			if msg.Button == tea.MouseWheelUp {
				by = -1
			}
			return e, e.move(by)
		}
	case tea.MouseClickMsg:
		if msg.Button == tea.MouseLeft {
			_, spots := e.draw(e.m.winW, e.m.winH-1)
			for _, s := range spots {
				if msg.Y == s.y && msg.X >= s.from && msg.X < s.to {
					return s.do(msg.X - s.from)
				}
			}
		}
	case tea.KeyPressMsg:
		return e.key(msg.String())
	}
	return e, nil
}

func (e *editor) key(k string) (overlay, tea.Cmd) {
	if e.walking {
		if next, cmd, used := e.walkKey(k); used {
			return next, cmd
		}
	}
	switch k {
	case "esc":
		return e.leave()
	case "up", "k":
		return e, e.move(-1)
	case "down", "j":
		return e, e.move(1)
	case "tab":
		e.focus = (e.focus + 1) % partCount
	case "shift+tab":
		e.focus = (e.focus + partCount - 1) % partCount
	case "left", "right", "shift+left", "shift+right":
		by := 1.0
		if strings.HasPrefix(k, "shift+") {
			by = big
		}
		if strings.HasSuffix(k, "left") {
			by = -by
		}
		if e.focus == partSliders {
			return e.adjust(e.slider, by)
		}
	case "[":
		return e.adjust(lightness, -1)
	case "]":
		return e.adjust(lightness, 1)
	case "{":
		return e.adjust(lightness, -big)
	case "}":
		return e.adjust(lightness, big)
	case "-":
		return e.adjust(strength, -1)
	case "=":
		return e.adjust(strength, 1)
	case "_":
		return e.adjust(strength, -big)
	case "+":
		return e.adjust(strength, big)
	case ",":
		return e.adjust(hue, -1)
	case ".":
		return e.adjust(hue, 1)
	case "<":
		return e.adjust(hue, -big)
	case ">":
		return e.adjust(hue, big)
	case "#":
		slot := e.slot()
		return colorInput("Color for "+slot.String(), func(c theme.RGB) (overlay, tea.Cmd) { return e.did(e.s.set(slot, c)) }, to(e)), nil
	case "1", "2", "3", "4", "5", "6", "7", "8":
		return e.use(int(k[0] - '1'))
	case "enter":
		switch e.focus {
		case partColors:
			e.focus = partSliders
		case partSuggestions:
			return e.use(e.sug)
		case partWarnings:
			return e.fixThis()
		}
	case "l":
		return e.did(e.s.toggleLock(e.slot()))
	case "a":
		e.s.toggleAutoFill()
		return e, e.changed()
	case "r":
		return e.refill()
	case "u":
		return e.did(e.s.undo())
	case "U":
		return e.did(e.s.redo())
	case "c":
		e.compare = !e.compare
		if e.compare {
			old := e.now()
			old.Palette = e.opened
			return e, e.m.showTheme(old.Theme())
		}
		return e, e.show()
	case "f":
		return e.fixThis()
	case "F":
		return e.fixAll()
	case "m":
		if e.warn < len(e.warnings) {
			e.hidden[e.warnings[e.warn]] = true
			e.refresh()
			e.m.note = "Hidden. It comes back if one of its colors changes."
		}
	case "s":
		return e.askName(), nil
	case "x":
		return e.m.exportBox(e.now(), e), nil
	case "?":
		return &box{m: e.m, title: "Keys", text: func(int) []string { return editorHelp }, back: to(e)}, nil
	}
	return e, nil
}

var editorHelp = []string{
	"Tab next part       ↑↓ move   ←→ adjust",
	"[ ] lightness       - = strength    , . hue",
	"Shift               bigger steps",
	"#  type a color     1-8 use a suggestion",
	"l  yours or not     a  auto-fill on or off",
	"r  refill others    c  compare with before",
	"u  undo             U  redo",
	"f  fix this         F  fix all    m  keep mine",
	"s  save             x  export",
}

// walkKey handles the keys that differ while going color by color.
func (e *editor) walkKey(k string) (next overlay, cmd tea.Cmd, used bool) {
	on := func() {
		if e.cur == len(e.order)-1 {
			e.walking, e.focus = false, partColors
			e.m.note = "That was the last color. Press s to save."
			return
		}
		e.goTo(e.cur + 1)
	}
	slot := e.slot()
	switch k {
	case "enter":
		if e.focus == partSuggestions || e.focus == partWarnings {
			return e, nil, false
		}
		changed := e.s.set(slot, e.s.palette.Colors[slot])
		on()
		next, cmd = e.did(changed)
	case "tab":
		changed := e.s.palette.Locked[slot] && e.s.toggleLock(slot)
		on()
		next, cmd = e.did(changed)
	case "esc":
		switch {
		case e.cur > 0:
			e.goTo(e.cur - 1)
			return e, nil, true
		case e.base != nil && e.base.Palette == e.s.palette && e.base.AutoFill == e.s.autoFill:
			e.m.drafts.forget()
			cmd := func() tea.Msg { // it may have been written before an undo
				if err := e.m.deps.Mine.DeleteDraft(e.entry.ID); err != nil {
					return noteMsg(err.Error())
				}
				return nil
			}
			next, show := e.beforeWalk()
			return next, tea.Batch(show, cmd), true
		}
		next, cmd = e.leave()
	case "e":
		e.walking, e.focus = false, partColors
		return e, nil, true
	default:
		return e, nil, false
	}
	return next, cmd, true
}

// refill offers new colors for everything that isn't the user's.
func (e *editor) refill() (overlay, tea.Cmd) {
	f := builder.Refill(e.s.palette)
	if len(f.Changes) == 0 {
		e.m.note = "Nothing to refill. The other colors already follow yours."
		return e, nil
	}
	b := &box{m: e.m, title: "Refill the colors that aren't yours?", back: to(e), text: e.lists("", f.Changes)}
	b.rows = []boxRow{{key: "y", label: "Refill", do: func() (overlay, tea.Cmd) { return e.apply(f, false, false, e.refill) }},
		{key: "n", label: "Cancel", do: to(e)}}
	return b, nil
}

// apply makes a change that was agreed to. If the colors moved on since,
// again shows the new proposal instead.
func (e *editor) apply(f builder.Fix, allowLocked, keep bool, again action) (overlay, tea.Cmd) {
	switch err := e.s.apply(f, allowLocked, keep); {
	case errors.Is(err, builder.ErrStale):
		return again()
	case err != nil:
		e.m.note = err.Error()
		return e, nil
	}
	return e, e.changed()
}

// lists shows old and new colors under a heading.
func (e *editor) lists(heading string, changes []builder.Change) func(int) []string {
	return func(w int) []string {
		var out []string
		if heading != "" {
			out = append(out, heading)
		}
		cell := 26
		if e.m.deps.NoColor {
			cell = 34
		}
		line := ""
		for _, c := range changes {
			if line != "" && width(line)+cell > w {
				out, line = append(out, line), ""
			}
			line += fit(fit(c.Slot.String(), 15)+swatch(c.Old, e.m.deps.NoColor)+" "+swatch(c.New, e.m.deps.NoColor), cell)
		}
		return append(out, line)
	}
}

func (e *editor) fixThis() (overlay, tea.Cmd) {
	if e.warn >= len(e.warnings) {
		e.m.note = "Nothing to fix."
		return e, nil
	}
	w := e.warnings[e.warn]
	if w.Kind == builder.MidTone {
		with := func(c theme.RGB) func() theme.Theme {
			return func() theme.Theme {
				t := e.s.filled(e.s.palette.With(builder.Background, c)).Theme(e.entry.Name)
				t.ID = e.entry.ID
				return t
			}
		}
		b := e.m.midToneBox(w.Color, func(c theme.RGB) (overlay, tea.Cmd) {
			if c == w.Color {
				e.hidden[w] = true
				e.refresh()
				return e, e.show()
			}
			return e.did(e.s.set(builder.Background, c))
		}, with, func() (overlay, tea.Cmd) { return e, e.show() })
		return b.open()
	}
	f := e.fix(w)
	if len(f.Changes) == 0 {
		e.m.note = "HexRex found no fix for this one. Press m to hide it."
		return e, nil
	}
	if !f.TouchesLocked() {
		if !f.Solved {
			e.m.note = "That helps, but doesn't fully solve it."
		}
		return e.apply(f, false, true, e.fixThis)
	}
	question := "This changes colors you picked. Change them?"
	if own := lockedOnly(f, true); len(own.Changes) == 1 {
		c := own.Changes[0]
		question = fmt.Sprintf("This changes a color you picked, %s to %s. Change it?", c.Old.Hex(), c.New.Hex())
	}
	if !f.Solved {
		question += " It helps, but doesn't fully solve the problem."
	}
	b := &box{m: e.m, title: "Fix this", back: to(e), text: func(w int) []string {
		return append(says(question)(w), e.lists("", f.Changes)(w)...)
	}}
	b.rows = []boxRow{{key: "y", label: "Change it", do: func() (overlay, tea.Cmd) { return e.apply(f, true, true, e.fixThis) }},
		{key: "n", label: "Keep mine", do: to(e)}}
	return b, nil
}

// lockedOnly is the part of a fix that changes the user's colors, or the rest.
func lockedOnly(f builder.Fix, locked bool) builder.Fix {
	out := builder.Fix{Solved: f.Solved}
	for _, c := range f.Changes {
		if c.Locked == locked {
			out.Changes = append(out.Changes, c)
		}
	}
	return out
}

func (e *editor) fixAll() (overlay, tea.Cmd) {
	f := builder.FixAll(e.s.palette)
	if len(f.Changes) == 0 {
		e.m.note = "Nothing that HexRex can fix."
		return e, nil
	}
	own, others := lockedOnly(f, true), lockedOnly(f, false)
	b := &box{m: e.m, title: "Fix all", back: to(e)}
	b.text = func(w int) []string {
		var out []string
		if !f.Solved {
			out = wrap("This helps, but doesn't solve every problem.", w)
		}
		if len(own.Changes) > 0 {
			out = append(out, e.lists("Colors you picked:", own.Changes)(w)...)
		}
		if len(others.Changes) > 0 {
			out = append(out, e.lists("Other colors:", others.Changes)(w)...)
		}
		return out
	}
	b.rows = []boxRow{{key: "y", label: "Change all", do: func() (overlay, tea.Cmd) { return e.apply(f, true, true, e.fixAll) }}}
	if len(own.Changes) > 0 && len(others.Changes) > 0 {
		b.rows = append(b.rows, boxRow{key: "o", label: "Only the ones I didn't pick", do: func() (overlay, tea.Cmd) { return e.apply(others, false, true, e.fixAll) }})
	}
	b.rows = append(b.rows, boxRow{key: "n", label: "Cancel", do: to(e)})
	return b, nil
}

// askName keeps the theme in Mine first, so nothing that happens in Rex can
// lose it. Then the usual save menu opens.
func (e *editor) askName() overlay {
	b := &input{title: "Name your theme", value: e.entry.Name, limit: maxName, back: to(e)}
	b.text = says("Next, you choose how to use it in Rex.")
	if old, ok := e.m.usedInRex(e.entry.ID); ok && !sameTheme(old, e.now().Theme()) {
		if old.Name == e.entry.Name {
			b.value = e.m.nextName(e.entry.Name)
		}
		b.text = says("Rex will keep the earlier version too. " + removal(old.Name))
	}
	b.accept = func(name string) (overlay, tea.Cmd, string) {
		done := e.now()
		done.Name, done.Updated = theme.CleanText(name), e.s.clock()
		if done.Name == "" {
			return nil, nil, "A theme needs a name."
		}
		e.m.drafts.forget()
		if err := e.m.deps.Mine.Save(done); err != nil {
			e.changed() // keep trying to save the draft
			return nil, nil, "Couldn't save it: " + err.Error()
		}
		var show tea.Cmd
		if e.compare {
			show = e.m.showTheme(done.Theme())
		}
		next, cmd := e.m.openSave(done.Theme())
		return next, tea.Batch(show, cmd), ""
	}
	return b
}

// spot is a place to click. The action gets the distance from its left edge.
type spot struct {
	y, from, to int
	do          func(x int) (overlay, tea.Cmd)
}

type spots []spot

func (s *spots) add(y, from, to int, do func(x int) (overlay, tea.Cmd)) {
	*s = append(*s, spot{y, from, to, do})
}

func (e *editor) View(w, h int) string {
	lines, _ := e.draw(w, h)
	return strings.Join(lines, "\n")
}

func (e *editor) hints() []string {
	if e.walking {
		return []string{"Enter keep", "Tab skip", "←→ adjust", "1-8 suggestion", "# type", "e full editor", "? help"}
	}
	return []string{"Tab next part", "# type", "l keep", "u undo", "s save", "f fix", "? help"}
}

func (e *editor) marked(on bool, focus part, s string) string {
	switch {
	case !on:
		return "  " + s
	case e.focus == focus:
		return "> " + style(e.m.rowCode(), s)
	}
	return "> " + s
}

// draw returns the screen, and where to click on it.
func (e *editor) draw(w, h int) ([]string, []spot) {
	warnRows := 5
	if h < 16 {
		warnRows = 1
	} else if h < 24 {
		warnRows = 3
	}
	listW := 22
	if e.m.deps.NoColor {
		listW = 27
	} else if w >= 80 {
		listW = 32
	}
	body, panelW := h-2-warnRows, w-listW-3

	var clicks spots
	lines := []string{e.drawHeader(w)}
	list := e.drawColors(&clicks, listW, body, w >= 80)
	panel := e.drawPanel(&clicks, listW+2, panelW, body)
	for i := range list {
		p := ""
		if i < len(panel) {
			p = panel[i]
		}
		lines = append(lines, list[i]+"│ "+fit(p, panelW))
	}
	return append(lines, e.drawWarnings(&clicks, len(lines), w, warnRows)...), clicks
}

func (e *editor) drawHeader(w int) string {
	left := e.entry.Name
	if d, ok := e.m.deps.Mine.Get(e.entry.ID); ok && d.Draft {
		left += " (draft)"
	}
	if e.walking {
		left = fmt.Sprintf("Color %d of %d", e.cur+1, len(e.order))
	}
	right := tone(e.now().Theme().Light) + ", auto-fill off "
	if e.s.autoFill {
		right = tone(e.now().Theme().Light) + ", auto-fill on "
	}
	if e.compare {
		right = "As it was when you opened it "
	}
	return " " + fit(style(bold, left), w-2-width(right)) + " " + right
}

// drawColors lists the colors, with the highlighted one in view.
func (e *editor) drawColors(clicks *spots, listW, body int, wide bool) []string {
	noColor := e.m.deps.NoColor
	top := max(0, min(e.cur-body/2, len(e.order)-body))
	list := make([]string, body)
	for i := range list {
		row := top + i
		if row >= len(e.order) {
			list[i] = fit("", listW)
			continue
		}
		slot := e.order[row]
		c, yours := e.s.palette.Colors[slot], " "
		if e.s.palette.Locked[slot] {
			yours = "*"
		}
		text := yours + " " + fit(slot.String(), 14)
		if wide && !noColor {
			text += " " + c.Hex()
		}
		list[i] = fit(e.marked(row == e.cur, partColors, text)+" "+swatch(c, noColor), listW)
		clicks.add(1+i, 0, listW, func(int) (overlay, tea.Cmd) {
			e.focus = partColors
			if !e.walking {
				e.goTo(row)
			}
			return e, nil
		})
	}
	return list
}

// drawPanel shows the highlighted color, its sliders and its suggestions. x is
// where the panel starts.
func (e *editor) drawPanel(clicks *spots, x, panelW, body int) []string {
	slot := e.slot()
	whose := "not yours"
	if e.s.palette.Locked[slot] {
		whose = "yours *"
	}
	c := e.s.palette.Colors[slot]
	panel := []string{fit(style(bold, slot.String())+" "+c.Hex(), panelW-10) + " " + whose}
	exact := e.s.exactOf(slot)
	barW := panelW - 18
	for which := lightness; which < sliderCount; which++ {
		share, value := exact.L, fmt.Sprintf("%3.0f%%", 100*max(0, min(1, exact.L)))
		switch which {
		case strength:
			share = max(0, exact.C) / maxStrength
			value = fmt.Sprintf("%3.0f%%", 100*min(1, share))
		case hue:
			share, value = exact.H/360, fmt.Sprintf("%3.0f°", exact.H)
		}
		at := int(math.Round(max(0, min(1, share)) * float64(barW-1)))
		bar := strings.Repeat("-", at) + "|" + strings.Repeat("-", barW-1-at)
		y := 1 + len(panel)
		panel = append(panel, e.marked(which == e.slider, partSliders, fit(sliderNames[which], 9))+" "+bar+" "+value)
		clicks.add(y, x, x+12, func(int) (overlay, tea.Cmd) {
			e.focus, e.slider = partSliders, which
			return e, nil
		})
		clicks.add(y, x+12, x+12+barW, func(at int) (overlay, tea.Cmd) {
			e.focus, e.slider = partSliders, which
			return e.did(e.slideTo(which, float64(at)/float64(barW-1)))
		})
	}
	if body > 13 {
		panel = append(panel, "", "Suggestions")
	}
	columns := 1
	if room := max(1, body-len(panel)); len(e.suggestions) > room {
		columns = 2
	}
	if columns == 2 && e.focus == partSuggestions && e.sug < len(e.suggestions) { // the labels are cut off
		g := e.suggestions[e.sug]
		panel[0] = fit(style(bold, g.Color.Hex())+" "+theme.CleanText(g.Label()), panelW)
	}
	cellW := panelW / columns
	for i := 0; i < len(e.suggestions); i += columns {
		line, y := "", 1+len(panel)
		for j := i; j < min(i+columns, len(e.suggestions)); j++ {
			g := e.suggestions[j]
			color := ""
			if !e.m.deps.NoColor {
				color = swatch(g.Color, false) + " "
			}
			text := fit(theme.CleanText(g.Label()), cellW-3-width(color))
			if j == e.sug && e.focus == partSuggestions {
				text = style(e.m.rowCode(), text)
			}
			line += fit(fmt.Sprintf("%d %s%s", j+1, color, text), cellW)
			clicks.add(y, x+(j-i)*cellW, x+(j-i+1)*cellW, func(int) (overlay, tea.Cmd) {
				e.focus = partSuggestions
				return e.use(j)
			})
		}
		panel = append(panel, line)
	}
	return panel
}

// drawWarnings starts at screen line y.
func (e *editor) drawWarnings(clicks *spots, y, w, warnRows int) []string {
	noColor := e.m.deps.NoColor
	count := " No problems found "
	if n := len(e.warnings); n > 0 {
		count = fmt.Sprintf(" %d to check ", n)
	}
	if len(e.hidden) > 0 {
		count += "(some hidden) "
	}
	lines := []string{"──" + count + strings.Repeat("─", max(0, w-2-width(count)))}
	first := max(0, min(e.warn-warnRows+1, len(e.warnings)-warnRows))
	for i := first; i < min(first+warnRows, len(e.warnings)); i++ {
		problem := e.warnings[i]
		colors := ""
		if f := e.fix(problem); len(f.Changes) > 0 {
			colors = " " + swatch(f.Changes[0].Old, noColor) + " to " + swatch(f.Changes[0].New, noColor)
		}
		mark := "! "
		if !problem.Strong {
			mark = "· "
		}
		clicks.add(y+len(lines), 0, w, func(int) (overlay, tea.Cmd) {
			e.focus, e.warn = partWarnings, i
			return e, nil
		})
		lines = append(lines, e.marked(i == e.warn, partWarnings, fit(mark+warningText(problem), w-3-width(colors)))+colors)
	}
	return lines
}

// slideTo moves a slider to a share of its width.
func (e *editor) slideTo(which slider, share float64) bool {
	c := e.s.exactOf(e.slot())
	switch which {
	case lightness:
		return e.s.adjust(e.slot(), which, share-c.L)
	case strength:
		want := color.LCH{L: max(0, min(1, c.L)), C: share * maxStrength, H: c.H}.Fit().C
		return e.s.adjust(e.slot(), which, want-c.C)
	}
	return e.s.adjust(e.slot(), which, min(share*360, 359.9)-c.H)
}

func warningText(w builder.Warning) string {
	switch w.Kind {
	case builder.RedGreen:
		return "red and green look alike to color-blind people"
	case builder.MidTone:
		return "no text is easy to read on this background"
	}
	name := w.Slot.String()
	if w.Slot == builder.BrightBlack {
		name = "comments (bright black)"
	}
	return fmt.Sprintf("%s: hard to read, %.1f of %.1f", name, math.Floor(w.Value*10)/10, w.Limit)
}

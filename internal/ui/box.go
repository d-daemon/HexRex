package ui

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/d-daemon/hexrex/internal/theme"
)

// hinted is an overlay that belongs to the theme editor. It adds its keys to
// the status line, and its plain text stays readable with any theme.
type hinted interface{ hints() []string }

// action does something and says which overlay comes next.
type action func() (overlay, tea.Cmd)

// boxRow is one choice.
type boxRow struct {
	key    string // also chooses this row
	label  string
	swatch *theme.RGB
	look   func() theme.Theme // previewed while the row is highlighted
	do     action
}

// box shows text and choices.
type box struct {
	m        *model
	title    string
	text     func(w int) []string // may be nil
	rows     []boxRow
	keys     map[string]action // other keys
	more     []string          // hints for them
	back     action            // Esc; nil returns to the list
	cur, top int
}

// says is fixed text for a box.
func says(paragraphs ...string) func(int) []string {
	return func(w int) []string {
		var out []string
		for _, p := range paragraphs {
			out = append(out, wrap(p, w)...)
		}
		return out
	}
}

// to is an action that only opens something.
func to(o overlay) action { return func() (overlay, tea.Cmd) { return o, nil } }

func closeWith(o overlay, note string) (overlay, tea.Cmd) {
	return o, func() tea.Msg { return closeOverlayMsg{Note: note} }
}

// open shows a box, with the preview of its highlighted row.
func (b *box) open() (overlay, tea.Cmd) { return b, b.preview() }

func (b *box) preview() tea.Cmd {
	if b.cur < len(b.rows) && b.rows[b.cur].look != nil {
		return b.m.showTheme(b.rows[b.cur].look())
	}
	return nil
}

func (b *box) move(row int) tea.Cmd {
	row = max(0, min(row, len(b.rows)-1))
	if row == b.cur {
		return nil
	}
	b.cur = row
	return b.preview()
}

func (b *box) leave() (overlay, tea.Cmd) {
	if b.back != nil {
		return b.back()
	}
	return closeWith(b, "")
}

func (b *box) Update(msg tea.Msg) (overlay, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.MouseWheelMsg:
		if msg.Button == tea.MouseWheelUp {
			return b, b.move(b.cur - 1)
		} else if msg.Button == tea.MouseWheelDown {
			return b, b.move(b.cur + 1)
		}
	case tea.MouseClickMsg:
		_, first, count := b.arrange(b.m.winW, b.m.winH-1)
		if at := msg.Y - first; msg.Button == tea.MouseLeft && at >= 0 && at < count {
			b.cur = b.top + at
			return b.rows[b.cur].do()
		}
	case tea.KeyPressMsg:
		k := msg.String()
		if do := b.keys[k]; do != nil {
			return do()
		}
		switch k {
		case "esc":
			return b.leave()
		case "up", "k":
			return b, b.move(b.cur - 1)
		case "down", "j":
			return b, b.move(b.cur + 1)
		case "home":
			return b, b.move(0)
		case "end":
			return b, b.move(len(b.rows) - 1)
		case "enter":
			if len(b.rows) == 0 {
				return b.leave()
			}
			return b.rows[b.cur].do()
		}
		for _, r := range b.rows {
			if r.key != "" && k == r.key {
				return r.do()
			}
		}
	}
	return b, nil
}

// arrange returns the lines above the rows, and which screen lines hold rows.
func (b *box) arrange(w, h int) (above []string, first, count int) {
	above = []string{" " + style(bold, fit(b.title, min(width(b.title), w-2)))}
	if b.text != nil {
		above = append(above, "")
		for _, l := range b.text(w - 2) {
			above = append(above, " "+l)
		}
	}
	if len(b.rows) == 0 {
		return above, h, 0
	}
	if space := h - min(len(b.rows), 3) - 1; len(above) > space { // rows matter more
		above = above[:max(1, space)]
	}
	above = append(above, "")
	count = max(1, min(len(b.rows), h-len(above)))
	b.top = max(0, min(b.top, len(b.rows)-count))
	b.top = min(max(b.top, b.cur-count+1), b.cur)
	return above, len(above), count
}

func (b *box) View(w, h int) string {
	lines, _, count := b.arrange(w, h)
	for i := b.top; i < b.top+count; i++ {
		r := b.rows[i]
		color := ""
		if r.swatch != nil {
			color = swatch(*r.swatch, b.m.deps.NoColor) + " "
		}
		label := r.label
		if r.key != "" {
			label += " (" + r.key + ")"
		}
		pointer := "  "
		if i == b.cur {
			pointer = "> "
		}
		label = fit(label, w-3-width(color))
		if i == b.cur {
			label = style(b.m.rowCode(), label)
		}
		lines = append(lines, pointer+color+label)
	}
	return strings.Join(lines, "\n")
}

func (b *box) hints() []string {
	if len(b.rows) == 0 {
		return b.more
	}
	return append([]string{"↑↓ choose", "Enter select"}, b.more...)
}

// rowCode is how to mark a row. The usual accent may be hard to read in a
// theme that someone is still making.
func (m *model) rowCode() string {
	t := m.wanted
	if max(theme.Contrast(t.Background, t.ANSI[accent]), theme.Contrast(t.Foreground, t.ANSI[accent])) < 4.5 {
		return reverse
	}
	return accentCode(t, m.showing, m.deps.NoColor)
}

// input asks for a line of text.
type input struct {
	title, value string
	text         func(w int) []string
	limit        int
	problem      string
	accept       func(string) (next overlay, cmd tea.Cmd, problem string) // stays open if there's a problem
	back         action                                                   // nil returns to the list
}

func (b *input) add(s string) {
	r := []rune(b.value)
	for _, c := range s {
		if !unicode.In(c, unicode.Cc, unicode.Cf) && c != unicode.ReplacementChar && len(r) < b.limit {
			r = append(r, c)
		}
	}
	b.value, b.problem = string(r), ""
}

func (b *input) Update(msg tea.Msg) (overlay, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		b.add(msg.Content)
	case tea.KeyPressMsg:
		switch k := msg.String(); k {
		case "esc":
			if b.back != nil {
				return b.back()
			}
			return closeWith(b, "")
		case "enter":
			next, cmd, problem := b.accept(b.value)
			if problem != "" {
				b.problem = problem
				return b, nil
			}
			return next, cmd
		case "backspace":
			r := []rune(b.value)
			b.value, b.problem = string(r[:max(0, len(r)-1)]), ""
		case "ctrl+u":
			b.value, b.problem = "", ""
		default:
			b.add(msg.Key().Text)
		}
	}
	return b, nil
}

func (b *input) View(w, _ int) string {
	end := []rune(b.value)
	for width(string(end)) > w-5 {
		end = end[1:]
	}
	lines := []string{" " + style(bold, b.title), "", " > " + string(end) + style(reverse, " "), ""}
	var text []string
	if b.problem != "" {
		text = wrap(b.problem, w-2)
	} else if b.text != nil {
		text = b.text(w - 2)
	}
	for _, l := range text {
		lines = append(lines, " "+l)
	}
	return strings.Join(lines, "\n")
}

func (b *input) hints() []string { return []string{"Enter accept", "Ctrl-U clear"} }

// colorInput asks for a hex value.
func colorInput(title string, accept func(theme.RGB) (overlay, tea.Cmd), back action) *input {
	return &input{title: title, limit: 32, text: says("Six digits, such as #7aa2f7."), back: back,
		accept: func(s string) (overlay, tea.Cmd, string) {
			c, err := theme.ParseHex(strings.TrimSpace(s))
			if err != nil {
				return nil, nil, "That isn't a color. Type six digits from 0 to 9 and a to f, such as #7aa2f7."
			}
			next, cmd := accept(c)
			return next, cmd, ""
		}}
}

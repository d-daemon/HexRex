package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// overlay covers the list and gets every key except Ctrl-C. To close, it
// sends a closeOverlayMsg.
type overlay interface {
	Update(tea.Msg) (overlay, tea.Cmd)
	View(width, height int) string
}

type closeOverlayMsg struct {
	Note     string // status line text, or ""
	Original bool   // panes were reset, so the original colors are showing
}

type help struct{}

func (h help) Update(msg tea.Msg) (overlay, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc", "?", "enter", "q":
			return h, func() tea.Msg { return closeOverlayMsg{} }
		}
	}
	return h, nil
}

func (help) View(int, int) string {
	return strings.Join([]string{
		"",
		" " + style(bold, "Keys"),
		" ↑ ↓ PgUp PgDn    Move and preview. ↑ at the top goes to the end",
		" ← →, Tab         Previous or next list",
		" /                Search this list. ← → search the others",
		" Enter            Use this theme now",
		" s                Set it for light or dark mode only",
		" f                Add or remove a favorite",
		" c                Compare with the original",
		" n, e             Make a theme, or start from this one",
		" Esc              Back, then quit",
		" ★ favorite   ☼ light   ! some text may be hard to read",
	}, "\n")
}

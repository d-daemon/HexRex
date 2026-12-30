package ui

import (
	"context"
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/d-daemon/hexrex/internal/builder"
	"github.com/d-daemon/hexrex/internal/save"
	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	firstRunHint = "Arrows to preview, Enter to use one, Esc to leave."
	skippedDelay = 700 * time.Millisecond // a paint has succeeded or failed by then
)

type (
	noteMsg           string   // shows a line until the next key press
	catalogChangedMsg struct{} // rebuild lists, keep the highlight by ID
	favoriteMsg       struct{ err error }
	restoredMsg       struct{ err error }
	skippedMsg        struct{ seq int }
)

type model struct {
	deps         Deps
	gate         *gate
	drafts       drafter
	draftSeq     int // counts changes, so only the last one is written
	index        *builder.Index
	stopDownload func() // cancels the running download, if any

	after func(time.Duration, tea.Msg) tea.Cmd // a timer, except in tests

	tabs   []tab
	active int
	counts []int             // themes per tab, after the search
	marks  map[string]string // tab ID to the theme highlighted there

	themes    []theme.Theme // rows of the active tab
	actions   []actionRow   // rows after the themes
	repeated  map[string]bool
	favorites map[string]bool
	cur, top  int         // highlighted row, and first visible row
	current   theme.Theme // the last highlighted theme

	query  string
	typing bool

	showing   bool // the preview is on screen, not the original colors
	compare   bool
	restoring bool
	pending   bool        // show the wanted theme once restoring is done
	wanted    theme.Theme // the theme that was asked for last
	seq       int         // counts previews
	told      int         // skipped panes already mentioned

	quick quickSave

	overlay    overlay
	note       string
	winW, winH int
	quitting   bool
}

func newModel(d Deps, g *gate) *model {
	m := &model{
		deps: d, gate: g, tabs: buildTabs(d.Catalog, d.Store), marks: map[string]string{}, note: d.Notice,
		after: func(d time.Duration, msg tea.Msg) tea.Cmd { return tea.Tick(d, func(time.Time) tea.Msg { return msg }) },
	}
	m.drafts.lib = d.Mine
	m.addMine()
	g.first = func() {
		save.ClearPending(d.Store.Dir())
		save.SetEscGoesBack(d.Store.Dir(), d.BlockID, false)
	} // nothing may be saved after quitting
	m.addOffers()
	last := d.Store.LastTab()
	if last == "" && m.note == "" {
		m.note = firstRunHint
	}
	m.active = max(0, slices.IndexFunc(m.tabs, func(t tab) bool { return t.ID == last }))
	m.reload()
	if len(m.themes) > 0 {
		m.current = m.themes[0]
		m.marks[m.tabs[m.active].ID] = m.current.ID
	}
	return m
}

func (m *model) Init() tea.Cmd { return nil }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.quitting {
		return m, nil
	}
	_, cmd := m.update(msg)
	if next := m.sync(); next != nil {
		cmd = tea.Batch(cmd, next)
	}
	return m, cmd
}

func (m *model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.winW, m.winH = msg.Width, msg.Height
		m.scroll()
		return m, nil
	case closeOverlayMsg:
		m.overlay, m.note = nil, msg.Note
		if msg.Original {
			m.showing, m.compare, m.pending = false, false, false
		}
		onAction := m.cur - len(m.themes)
		m.reload() // a save adds to the recent themes
		if i := m.row(m.current.ID); msg.Original && i >= 0 {
			m.current = m.themes[i] // it may have been edited, but leave the panes alone
		}
		var cmd tea.Cmd
		if onAction >= 0 && onAction < len(m.actions) {
			cmd = m.move(len(m.themes) + onAction)
		} else {
			cmd = m.find(m.current.ID, m.cur)
		}
		// An editor may have previewed something else.
		if (m.showing || m.pending) && !sameTheme(m.wanted, m.current) {
			cmd = m.show()
		}
		return m, cmd
	case quickSettledMsg, quickReadMsg, quickWatchMsg, quickResultMsg:
		return m, m.quickUpdate(msg)
	case quickDirectMsg:
		m.quick.state = msg.state
		step, err := m.quickPlan(msg.t)
		if err != nil {
			return m, m.quickResult(quickResultMsg{t: msg.t, step: step, err: err, state: msg.state})
		}
		return m, m.quickConfirm(msg.t, step, true)
	case catalogChangedMsg:
		m.reload()
		return m, m.find(m.current.ID, 0)
	case downloadedMsg:
		return m, m.downloaded(msg)
	case removedMsg:
		return m, m.removed(msg)
	case noteMsg:
		m.note = string(msg)
		return m, nil
	case favoriteMsg:
		if msg.err != nil {
			m.note = "Couldn't save the favorite: " + msg.err.Error()
			return m, nil
		}
		m.reload()
		return m, m.find(m.current.ID, m.cur)
	case restoredMsg:
		m.restoring = false
		if msg.err != nil {
			m.note = msg.err.Error()
		}
		if m.pending {
			m.pending = false
			return m, m.showTheme(m.wanted)
		}
		return m, nil
	case draftMsg:
		if msg.seq != m.draftSeq {
			return m, nil
		}
		return m, func() tea.Msg {
			if err := m.drafts.flush(); err != nil {
				return noteMsg("Couldn't keep the draft: " + err.Error())
			}
			return nil
		}
	case skippedMsg:
		m.noteSkipped(msg.seq)
		return m, nil
	case tea.KeyPressMsg:
		m.note = ""
		if msg.String() == "ctrl+c" {
			return m, m.quit()
		}
	}
	if m.overlay != nil {
		var cmd tea.Cmd
		m.overlay, cmd = m.overlay.Update(msg)
		return m, cmd
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m, m.key(msg)
	case tea.PasteMsg:
		if m.typing {
			return m, m.search(m.query + msg.Content)
		}
	case tea.MouseClickMsg:
		if msg.Button == tea.MouseLeft {
			return m, m.click(msg.X, msg.Y)
		}
	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelUp:
			return m, m.move(m.cur - 1)
		case tea.MouseWheelDown:
			return m, m.move(m.cur + 1)
		}
	}
	return m, nil
}

// reload reads every tab again, with the current search.
func (m *model) reload() {
	m.counts = make([]int, len(m.tabs))
	for i, t := range m.tabs {
		themes := t.Themes(m.query)
		m.counts[i] = len(themes)
		if i == m.active {
			m.themes, m.actions = themes, nil
			if t.Extra != nil {
				m.actions = t.Extra(m.query)
			}
		}
	}
	m.repeated = map[string]bool{}
	seen := map[string]bool{}
	for _, t := range m.themes {
		m.repeated[t.Name] = seen[t.Name]
		seen[t.Name] = true
	}
	m.favorites = map[string]bool{}
	for _, t := range m.deps.Store.Favorites() {
		m.favorites[t.ID] = true
	}
}

// row is where a theme is in the list, or -1.
func (m *model) row(id string) int {
	return slices.IndexFunc(m.themes, func(t theme.Theme) bool { return t.ID == id })
}

func sameTheme(a, b theme.Theme) bool {
	return a.ID == b.ID && builder.FromTheme(a) == builder.FromTheme(b)
}

// find highlights a theme by ID, or else a row by number.
func (m *model) find(id string, otherwise int) tea.Cmd {
	i := m.row(id)
	if i < 0 {
		i = otherwise
	}
	return m.move(i)
}

// move highlights a row, or the nearest one there is.
func (m *model) move(row int) tea.Cmd {
	m.cur = max(0, min(row, len(m.themes)+len(m.actions)-1))
	m.scroll()
	if m.cur < len(m.themes) {
		return m.setHighlight(m.themes[m.cur])
	}
	return nil
}

func (m *model) scroll() {
	rows := max(1, m.layout().rows)
	m.top = max(0, min(m.top, len(m.themes)+len(m.actions)-rows))
	m.top = min(max(m.top, m.cur-rows+1), m.cur)
}

// selected returns the highlighted theme, unless the highlight is on another
// kind of row or the list is empty.
func (m *model) selected() (theme.Theme, bool) {
	if m.cur < len(m.themes) {
		return m.themes[m.cur], true
	}
	return theme.Theme{}, false
}

// setHighlight is the only place that starts a preview of a new theme.
func (m *model) setHighlight(t theme.Theme) tea.Cmd {
	m.marks[m.tabs[m.active].ID] = t.ID
	same := sameTheme(t, m.current)
	m.current = t
	if same {
		return nil
	}
	return m.show()
}

func (m *model) show() tea.Cmd { return m.showTheme(m.current) }

// showTheme previews any theme, such as one that's being edited.
func (m *model) showTheme(t theme.Theme) tea.Cmd {
	m.compare, m.wanted = false, t
	if m.restoring {
		m.pending = true
		return nil
	}
	m.showing = true
	m.gate.Show(t)
	m.seq++
	return m.after(skippedDelay, skippedMsg{m.seq})
}

func (m *model) noteSkipped(seq int) {
	if seq != m.seq || !m.showing {
		return
	}
	n := m.gate.p.Skipped()
	if n == m.told {
		return
	}
	m.told = n
	switch n {
	case 0:
	case 1:
		m.note = "1 pane couldn't be previewed"
	default:
		m.note = fmt.Sprintf("%d panes couldn't be previewed", n)
	}
}

// toggleCompare switches between the original colors and the highlighted theme.
func (m *model) toggleCompare() tea.Cmd {
	if _, ok := m.selected(); !ok {
		return nil
	}
	if m.restoring {
		m.pending = !m.pending
		m.compare = !m.pending
		return nil
	}
	if !m.showing {
		return m.show()
	}
	m.showing, m.compare, m.restoring = false, true, true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), restoreLimit)
		defer cancel()
		return restoredMsg{m.gate.p.Restore(ctx)}
	}
}

func (m *model) openTab(i int) tea.Cmd {
	m.active, m.typing = i, false
	m.reload()
	m.top = 0
	return m.find(m.marks[m.tabs[i].ID], 0)
}

// startSearch searches every theme, not only the short popular lists.
func (m *model) startSearch() tea.Cmd {
	m.typing = true
	if !isPopular(m.tabs[m.active].ID) {
		return nil
	}
	m.active = slices.IndexFunc(m.tabs, func(t tab) bool { return t.ID == allTab })
	m.reload()
	m.top = 0
	return m.find(m.current.ID, 0)
}

func (m *model) search(q string) tea.Cmd {
	m.query = cleanQuery(q)
	m.reload()
	return m.find(m.current.ID, 0)
}

func (m *model) toggleFavorite() tea.Cmd {
	t, ok := m.selected()
	if !ok {
		return nil
	}
	return func() tea.Msg { // writing to disk can be slow
		_, err := m.deps.Store.ToggleFavorite(t)
		return favoriteMsg{err}
	}
}

func (m *model) quit() tea.Cmd {
	m.quitting = true
	q := m.quick
	// Esc can follow Enter before HexRex has seen that Rex took the theme.
	saved := q.working || q.waiting && save.Taken(m.deps.Store.Dir())
	if m.stopDownload != nil {
		m.stopDownload()
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), restoreLimit)
		defer cancel()
		if saved {
			m.deps.Store.AddRecent(q.theme)
		}
		m.gate.close(ctx) // Run restores again and reports what's left
		return tea.QuitMsg{}
	}
}

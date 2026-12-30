package ui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/d-daemon/hexrex/internal/save"
	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	offerDelay = 80 * time.Millisecond // so scrolling doesn't write a file per theme
	stateAge   = 10 * time.Second      // read Rex's settings again after this

	savingNote = "Saving…"
)

// quickSave keeps the highlighted theme on offer to the plugin, so that one
// Enter in the list makes it the current theme.
type quickSave struct {
	on    bool // a theme is on offer, or will be after a short wait
	theme theme.Theme
	seq   int // counts offers, so an old timer does nothing

	state  save.State
	readAt time.Time

	step    save.Request
	waiting bool // pending.json was written, and the plugin may take it
	offered time.Time
	hold    bool         // too early: this may still be the Enter that opened HexRex
	working bool         // checking what Rex did
	saved   *theme.Theme // just saved, and still highlighted
	back    bool         // Esc goes back instead of quitting
}

type (
	quickSettledMsg struct{ seq int }
	quickReadMsg    struct {
		seq   int
		state save.State
	}
	quickWatchMsg  struct{ seq int }
	quickResultMsg struct {
		t     theme.Theme
		step  save.Request
		res   save.Result
		err   error
		state save.State // afterward
		store error
	}
)

// offerable is the theme that Enter would use now.
func (m *model) offerable() (theme.Theme, bool) {
	t, ok := m.selected()
	if !ok || m.quick.working || m.overlay != nil || m.layout().kind == tooSmall {
		return t, false
	}
	if e, own := m.own(); own && e.Draft && m.isOwnTab() {
		return t, false // Enter opens the editor
	}
	return t, m.quick.saved == nil
}

// sync runs after every message, so the offer always matches the screen.
func (m *model) sync() tea.Cmd {
	q := &m.quick
	if t, ok := m.selected(); q.saved != nil && ok && !sameTheme(*q.saved, t) {
		q.saved = nil
	}
	if m.quitting || !m.deps.Loaded {
		return nil
	}
	if back := m.overlay != nil || m.typing || m.query != ""; back != q.back {
		q.back = back
		save.SetEscGoesBack(m.deps.Store.Dir(), m.deps.BlockID, back)
	}
	t, ok := m.offerable()
	if ok == q.on && (!ok || sameTheme(t, q.theme)) {
		return nil
	}
	first := !q.on
	if m.quickWithdraw() {
		return m.quickTaken()
	}
	q.hold = first
	if !ok {
		return nil
	}
	q.on, q.theme = true, t
	return m.quickWait()
}

func (m *model) quickWait() tea.Cmd {
	wait := offerDelay
	if m.quick.hold {
		wait = settleTime
	}
	return m.after(wait, quickSettledMsg{m.quick.seq})
}

// quickWithdraw ends the offer, and tells whether the plugin took it first.
func (m *model) quickWithdraw() (taken bool) {
	q := &m.quick
	if q.waiting {
		taken, _ = save.Withdraw(m.deps.Store.Dir()) // it goes stale by itself if this fails
	}
	q.on, q.waiting = false, false
	q.seq++
	return taken
}

func (m *model) quickUpdate(msg tea.Msg) tea.Cmd {
	q := &m.quick
	switch msg := msg.(type) {
	case quickSettledMsg:
		if msg.seq != q.seq || !q.on {
			return nil
		}
		q.hold = false
		if time.Since(q.readAt) < stateAge {
			return m.quickOffer()
		}
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), readLimit)
			defer cancel()
			return quickReadMsg{msg.seq, save.Read(ctx, m.deps.Rex)}
		}
	case quickReadMsg:
		q.state, q.readAt = msg.state, time.Now()
		if msg.seq == q.seq && q.on {
			return m.quickOffer()
		}
	case quickWatchMsg:
		if msg.seq != q.seq || !q.waiting {
			return nil
		}
		if save.Taken(m.deps.Store.Dir()) {
			return m.quickTaken()
		}
		if time.Since(q.offered) > refreshAfter {
			if m.quickWithdraw() {
				return m.quickTaken()
			}
			q.on = true
			renew := quickSettledMsg{q.seq}
			return func() tea.Msg { return renew }
		}
		return m.quickWatch()
	case quickResultMsg:
		return m.quickResult(msg)
	}
	return nil
}

func (m *model) quickWatch() tea.Cmd { return m.after(watchEvery, quickWatchMsg{m.quick.seq}) }

func (m *model) quickPlan(t theme.Theme) (save.Request, error) {
	light, dark := &t, (*theme.Theme)(nil)
	if !t.Light {
		light, dark = nil, &t
	}
	step, err := save.Plan(m.deps.Store.Dir(), m.quick.state, light, dark)
	step.MakeVisible(m.quick.state, t.Light)
	step.BlockID, step.Created = m.deps.BlockID, time.Now()
	return step, err
}

func (m *model) quickOffer() tea.Cmd {
	q := &m.quick
	step, err := m.quickPlan(q.theme)
	if err == nil && !m.gate.closed.Load() {
		if err = save.WritePending(m.deps.Store.Dir(), step); err == nil {
			q.step, q.waiting, q.offered = step, true, step.Created
			return m.quickWatch()
		}
	}
	if err != nil {
		m.note = "Can't save: " + err.Error()
	}
	return nil
}

// quickEnter handles an Enter that reached HexRex, so the plugin didn't use it.
func (m *model) quickEnter(t theme.Theme) tea.Cmd {
	q := &m.quick
	switch {
	case q.working && sameTheme(t, q.theme): // likely a held Enter
		m.note = savingNote
		return nil
	case q.working:
		m.note = m.stillSaving()
		return nil
	case q.saved != nil:
		m.note = theme.CleanText(t.Name) + " is already your current theme."
		return nil
	case !m.deps.Loaded:
		return m.quickApply(t)
	case q.waiting && save.Taken(m.deps.Store.Dir()):
		return m.quickTaken()
	case q.waiting:
		m.note = notPickedUp
		return nil
	case q.hold: // a held Enter keeps the wait going
		q.seq++
		return m.quickWait()
	}
	m.note = "Press Enter again to use " + theme.CleanText(t.Name) + "."
	return nil
}

// stillSaving says why another save has to wait.
func (m *model) stillSaving() string {
	return "Still saving " + theme.CleanText(m.quick.theme.Name) + ". Try again in a moment."
}

// quickTaken checks what became of an offer that the plugin took.
func (m *model) quickTaken() tea.Cmd {
	q := &m.quick
	q.on, q.waiting, q.working = false, false, true
	q.seq++
	return m.quickConfirm(q.theme, q.step, false)
}

// quickApply saves without the plugin, which needs Remote Control.
func (m *model) quickApply(t theme.Theme) tea.Cmd {
	q := &m.quick
	q.working, q.theme = true, t
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), readLimit)
		defer cancel()
		state := save.Read(ctx, m.deps.Rex)
		return quickDirectMsg{t, state}
	}
}

type quickDirectMsg struct {
	t     theme.Theme
	state save.State
}

func (m *model) quickConfirm(t theme.Theme, step save.Request, apply bool) tea.Cmd {
	m.note = savingNote
	client, st := m.deps.Rex, m.deps.Store
	return func() tea.Msg {
		out := quickResultMsg{t: t, step: step}
		if apply {
			out.err = save.Apply(context.Background(), client, step)
		}
		if out.err == nil {
			out.res, out.err = save.Confirm(context.Background(), client, step)
		}
		if out.err == nil && out.res.Status == save.Done {
			out.store = st.AddRecent(t)
		}
		ctx, cancel := context.WithTimeout(context.Background(), readLimit)
		defer cancel()
		out.state = save.Read(ctx, client)
		return out
	}
}

func (m *model) quickResult(msg quickResultMsg) tea.Cmd {
	q := &m.quick
	before := q.state
	q.working, q.state, q.readAt = false, msg.state, time.Now()
	t := msg.t
	if msg.err != nil || msg.res.Status != save.Done {
		if m.overlay != nil {
			m.note = "Couldn't save " + theme.CleanText(t.Name) + "."
			return nil
		}
		// The save screen explains it, and offers the next step if there is one.
		s := &saveMenu{m: m, t: t, stage: saveWorking, state: before, step: msg.step, items: []saveItem{{current: true}}}
		m.overlay = s
		return s.result(msg.res, msg.err)
	}
	if m.overlay == nil {
		m.typing, m.query = false, "" // so that one Esc leaves
	}
	m.reload()
	move := m.find(m.current.ID, 0)
	if sameTheme(m.current, t) {
		q.saved = &t
	}
	m.note = savedNote(t, msg.step, true, msg.state)
	// Until they're reset, painted panes ignore the new theme.
	m.pending = (m.showing || m.pending) && !sameTheme(m.wanted, t)
	m.showing, m.compare, m.restoring = false, false, true
	return tea.Batch(move, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), restoreLimit)
		defer cancel()
		return restoredMsg{errors.Join(m.gate.p.Restore(ctx), msg.store)}
	})
}

// savedNote is the one line that confirms a save.
func savedNote(t theme.Theme, step save.Request, current bool, now save.State) string {
	name := theme.CleanText(t.Name)
	slot := tone(step.WantLight != nil)
	showing := now.Visible == "" || now.Visible == slot
	switch {
	case !current && showing:
		return name + " is now your " + slot + " theme."
	case !current:
		return name + " is now your " + slot + " theme. Rex is in " + now.Visible + " mode."
	case !showing:
		return "Saved " + name + ", but Rex isn't in " + slot + " mode yet."
	case step.Scheme != "" && step.OldScheme == "auto":
		return "Using " + name + ". Rex now stays in " + slot + " mode."
	}
	return "Using " + name + "."
}

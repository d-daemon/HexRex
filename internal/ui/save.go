package ui

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/save"
	"github.com/d-daemon/hexrex/internal/theme"
)

type saveStage int

const (
	saveReading  saveStage = iota // reading Rex's settings
	saveMenuOpen                  // choosing what to do
	saveNextStep                  // one more Enter is needed
	saveWorking                   // checking what Rex did
	saveFinished                  // any key closes
)

type saveItem struct {
	label       string
	light, dark *theme.Theme // what each slot should hold; nil means no change
	current     bool         // and make it show right away
	keep        bool         // changes nothing in Rex
}

// saveMenu offers every choice, and explains it when a save goes wrong.
type saveMenu struct {
	pending
	m     *model
	t     theme.Theme
	stage saveStage
	state save.State
	items []saveItem
	cur   int

	ready   bool // the next Enter counts
	current bool // the chosen theme should show right away
	last    save.Result

	lines    []string // what to say
	note     string   // for the status line after closing
	original bool     // the panes were reset
}

type (
	saveReadMsg struct {
		s     *saveMenu
		state save.State
	}
	saveSettledMsg struct {
		s   *saveMenu
		seq int
	}
	saveWatchMsg struct {
		s   *saveMenu
		seq int
	}
	saveResultMsg struct {
		s   *saveMenu
		res save.Result
		err error
	}
	saveResetMsg struct {
		s   *saveMenu
		err error
	}
)

func (m *model) openSave(t theme.Theme) (overlay, tea.Cmd) {
	s := &saveMenu{m: m, t: t}
	return s, func() tea.Msg { return saveReadMsg{s, m.readRex()} }
}

func (s *saveMenu) dir() string { return s.m.deps.Store.Dir() }

func tone(light bool) string {
	if light {
		return "light"
	}
	return "dark"
}

func (s *saveMenu) buildItems() {
	slot := func(light bool) saveItem {
		it := saveItem{label: "Set as " + tone(light) + " theme"}
		if light {
			it.light = &s.t
		} else {
			it.dark = &s.t
		}
		return it
	}
	now := slot(s.t.Light)
	now.label, now.current = "Set as current theme", true
	s.items = []saveItem{now, slot(true), slot(false)}
	if !s.state.Known() { // the other slot couldn't be put back
		s.items = []saveItem{now, slot(s.t.Light)}
	}
	if s.t.Origin == theme.Mine {
		s.items = append(s.items, saveItem{label: "Only keep it in Mine", keep: true})
	}
}

func (s *saveMenu) Update(msg tea.Msg) (overlay, tea.Cmd) {
	switch msg := msg.(type) {
	case saveReadMsg:
		if msg.s != s || s.stage != saveReading {
			return s, nil
		}
		s.state, s.stage = msg.state, saveMenuOpen
		s.buildItems()
		return s, s.settle()
	case saveSettledMsg:
		if msg.s != s || msg.seq != s.seq {
			return s, nil
		}
		return s, s.offer()
	case saveWatchMsg:
		switch {
		case msg.s != s || msg.seq != s.seq || !s.waiting:
			return s, nil
		case s.gone(s.dir()):
			return s, s.taken()
		case s.old():
			return s, s.offer()
		}
		return s, s.watch()
	case saveResultMsg:
		if msg.s == s && s.stage == saveWorking {
			return s, s.result(msg.res, msg.err)
		}
	case saveResetMsg:
		if msg.s != s {
			return s, nil
		}
		s.original = true
		if msg.err != nil {
			s.lines = append(s.lines, msg.err.Error())
		}
		return s, nil
	case tea.KeyPressMsg:
		return s, s.key(msg)
	}
	return s, nil
}

func (s *saveMenu) key(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	// Rex may have taken the step a moment before this key arrived.
	if s.gone(s.dir()) {
		return s.taken()
	}
	switch s.stage {
	case saveFinished:
		return s.close()
	case saveWorking:
		return nil
	}
	switch k {
	case "esc":
		return s.close()
	case "enter":
		return s.enter()
	case "up", "k", "down", "j":
		if s.stage != saveMenuOpen {
			return nil
		}
		to := s.cur + 1
		if k == "up" || k == "k" {
			to = s.cur - 1
		}
		s.cur, s.lines = max(0, min(to, len(s.items)-1)), nil
		if s.ready {
			return s.offer() // the offer must always match the highlight
		}
		return s.settle()
	}
	return nil
}

// enter handles an Enter that reached HexRex, which means Rex didn't use it.
func (s *saveMenu) enter() tea.Cmd {
	switch {
	case s.stage == saveReading:
		return nil
	case s.stage == saveMenuOpen && s.ready && s.items[s.cur].keep:
		s.note = "Kept in Mine."
		return s.close()
	case !s.ready:
		return s.settle()
	case s.m.deps.Loaded:
		s.lines = append(s.stepLines(), notPickedUp)
		return nil
	}
	return s.apply()
}

// settle waits before the step is offered. Each call starts the wait again.
func (s *saveMenu) settle() tea.Cmd {
	s.withdraw()
	return s.m.after(settleTime, saveSettledMsg{s, s.seq})
}

func (s *saveMenu) watch() tea.Cmd { return s.m.after(watchEvery, saveWatchMsg{s, s.seq}) }

// withdraw ends the offer, and tells whether the plugin took it first.
func (s *saveMenu) withdraw() (taken bool) {
	s.ready = false
	return s.takeBack(s.dir())
}

// offer puts the highlighted choice, or the next step, up for the next Enter.
func (s *saveMenu) offer() tea.Cmd {
	if s.withdraw() {
		return s.taken()
	}
	s.ready = true
	step := s.step
	if s.stage == saveMenuOpen {
		it := s.items[s.cur]
		if it.keep {
			return nil
		}
		var err error
		if step, err = save.Plan(s.dir(), s.state, it.light, it.dark); err != nil {
			s.fail(err)
			return nil
		}
		if s.current = it.current; s.current {
			step.MakeVisible(s.state, s.t.Light)
		}
	}
	if err := s.put(s.m, step); err != nil {
		s.fail(err)
	}
	if !s.waiting {
		return nil
	}
	return s.watch()
}

func (s *saveMenu) fail(err error) {
	s.withdraw()
	s.finish("Couldn't save: " + err.Error())
}

func (s *saveMenu) finish(lines ...string) { s.stage, s.lines = saveFinished, lines }

// taken checks what became of a step that the plugin took.
func (s *saveMenu) taken() tea.Cmd {
	s.end()
	s.ready, s.stage = false, saveWorking
	step, client := s.step, s.m.deps.Rex
	return func() tea.Msg {
		res, err := confirm(client, step, false)
		return saveResultMsg{s, res, err}
	}
}

// apply saves without the plugin, which needs Remote Control. Follow-up steps
// don't need another key press then.
func (s *saveMenu) apply() tea.Cmd {
	s.withdraw()
	s.stage = saveWorking
	step, client := s.step, s.m.deps.Rex
	return func() tea.Msg {
		res, err := confirm(client, step, true)
		if err == nil && res.Status == save.NeedsStep {
			res, err = confirm(client, *res.Next, true)
		}
		return saveResultMsg{s, res, err}
	}
}

func (s *saveMenu) result(res save.Result, err error) tea.Cmd {
	s.last = res
	switch {
	case errors.Is(err, rex.ErrRemoteControlOff):
		s.finish("HexRex was started by hand, so it can't save.", "Open it from Rex's command palette: HexRex: Browse Themes.")
	case err != nil:
		s.finish("Couldn't save: " + err.Error())
	case res.Status == save.Unverified:
		s.finish("Rex was asked to save it, but HexRex couldn't check.")
	case res.Status == save.Done:
		return s.saved()
	case res.Next == nil:
		s.finish("That didn't work. Your themes haven't changed.")
		if s.imported() {
			s.lines = append(s.lines, removal(s.t.Name))
		}
	default:
		s.stage, s.step = saveNextStep, *res.Next
		s.lines = s.stepLines()
		return s.settle()
	}
	return nil
}

// stepLines asks for the next step, or returns nothing in the menu.
func (s *saveMenu) stepLines() []string {
	switch {
	case s.stage != saveNextStep:
		return nil
	case s.step.PutsBack():
		return []string{"That didn't work. Press Enter to put your themes back."}
	}
	return []string{"Added to Rex. Press Enter again to use it as your " + tone(s.step.WantLight != nil) + " theme."}
}

func (s *saveMenu) imported() bool {
	_, before := s.state.Find(s.t)
	return !before && len(s.step.Imports) > 0
}

// saved closes the menu with a line that says so. The panes are reset first:
// painted ones ignore the new theme.
func (s *saveMenu) saved() tea.Cmd {
	m, t, step, current := s.m, s.t, s.step, s.current
	if step.PutsBack() {
		s.finish("Your themes are back to what they were.", removal(t.Name))
		return func() tea.Msg { return saveResetMsg{s, m.restorePanes()} }
	}
	return func() tea.Msg {
		err := errors.Join(m.restorePanes(), m.deps.Store.AddRecent(t))
		note := savedNote(t, step, current, m.readRex())
		if err != nil {
			note += " " + err.Error()
		}
		return closeOverlayMsg{Note: note, Original: true}
	}
}

func removal(name string) string {
	return "To remove " + theme.CleanText(name) + " from Rex, open Rex Settings > Themes, find it under Custom Themes, and choose Delete from its menu."
}

func (s *saveMenu) close() tea.Cmd {
	if s.withdraw() {
		return s.taken()
	}
	note := s.note
	if s.stage == saveNextStep {
		note = "Added to Rex, but not in use."
		var changed []string
		for _, slot := range []struct {
			name, before, now string
		}{{"light", s.step.Before.Light, s.last.After.Light}, {"dark", s.step.Before.Dark, s.last.After.Dark}} {
			if slot.before != "" && slot.now != slot.before {
				changed = append(changed, slot.name)
			}
		}
		if len(changed) > 0 {
			note = "Not put back: your " + strings.Join(changed, " and ") + " theme changed. See Rex Settings > Themes."
		}
	}
	original := s.original
	return func() tea.Msg { return closeOverlayMsg{Note: note, Original: original} }
}

func (s *saveMenu) View(w, h int) string {
	var out []string
	say := func(lines ...string) {
		for _, l := range lines {
			for _, part := range wrap(l, w-2) {
				out = append(out, " "+part)
			}
		}
	}
	row := func(on bool, label string) {
		pointer := "  "
		if on {
			pointer = "> "
		}
		line := pointer + fit(label, w-3) + " "
		if on {
			line = style(accentCode(s.t, s.m.showing && !s.original, s.m.deps.NoColor), line)
		}
		out = append(out, line)
	}
	out = append(out, " "+style(bold, theme.CleanText(s.t.Name)), "")
	switch s.stage {
	case saveReading:
		say("Reading your current themes…")
	case saveWorking:
		say("Checking with Rex…")
	case saveMenuOpen:
		for i, it := range s.items {
			row(i == s.cur, it.label)
		}
		out = append(out, "")
		switch {
		case len(s.lines) > 0:
			say(s.lines...)
		case !s.ready:
			say("…")
		case s.items[s.cur].keep:
			say("Press Enter to finish. Rex doesn't change.")
		default:
			say("Press Enter to save.")
		}
		if !s.state.Known() {
			say("HexRex couldn't read your current themes, so one choice is missing.")
		}
		if s.state.SameName(s.t) {
			say("Rex already has a different theme by this name, and will keep both. A new name avoids confusion. " + removal(s.t.Name))
		}
		if _, ok := s.state.Find(s.t); ok {
			say("This theme is already in Rex. " + removal(s.t.Name))
		}
	case saveNextStep:
		say(s.lines...)
	case saveFinished:
		say(s.lines...)
		out = append(out, "", " Press any key to go back.")
	}
	return strings.Join(out, "\n")
}

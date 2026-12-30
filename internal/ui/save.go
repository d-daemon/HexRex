package ui

import (
	"context"
	"errors"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/save"
	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	// A held Enter that opened the menu must not also save. macOS starts
	// repeating a held key after about 375 ms.
	settleTime   = 450 * time.Millisecond
	watchEvery   = 50 * time.Millisecond
	refreshAfter = 5 * time.Minute // the plugin refuses a file that is 10 minutes old
	readLimit    = 2 * time.Second
	askAfter     = 300 * time.Millisecond // Rex needs a moment to show the new theme

	notPickedUp = "Rex didn't pick that up. Open the command palette and choose HexRex: Save."
)

type saveStage int

const (
	saveReading  saveStage = iota // reading Rex's settings
	saveMenuOpen                  // choosing what to do
	savePicking                   // choosing the other half of a pair
	saveNextStep                  // one more Enter is needed
	saveWorking                   // checking what Rex did
	saveFinished                  // any key closes
)

type saveItem struct {
	label       string
	light, dark *theme.Theme // what each slot should hold; nil means no change
	pick        bool         // needs a partner first
	keep        bool         // changes nothing in Rex
}

// saveMenu is what Enter and p open. Rex handles the Enter that saves: the
// plugin takes the waiting step, and HexRex notices that it's gone.
type saveMenu struct {
	m       *model
	t       theme.Theme
	partner *theme.Theme
	pair    bool // start at the pair
	stage   saveStage
	state   save.State
	items   []saveItem
	cur     int

	step    save.Request // what the next Enter does
	ready   bool         // the next Enter counts
	waiting bool         // pending.json was written, and the plugin may take it
	offered time.Time
	seq     int // counts waits, so an old timer does nothing
	last    save.Result

	query   string // in the partner list
	choices []theme.Theme
	pick    int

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
	saveAskMsg struct{ s *saveMenu }
)

// openSave opens the save menu, at the pair if pair is set.
func (m *model) openSave(t theme.Theme, pair bool) (overlay, tea.Cmd) {
	s := &saveMenu{m: m, t: t, pair: pair}
	if p, ok := m.deps.Catalog.Pair(t.ID); ok {
		s.partner = &p
	}
	return s, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), readLimit)
		defer cancel()
		return saveReadMsg{s, save.Read(ctx, m.deps.Rex)}
	}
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
		it := saveItem{label: "Use as your " + tone(light) + " theme"}
		if light {
			it.light = &s.t
		} else {
			it.dark = &s.t
		}
		return it
	}
	s.items = []saveItem{slot(s.t.Light)}
	defer func() {
		if s.t.Origin == "mine" {
			s.items = append(s.items, saveItem{label: "Only keep it in Mine", keep: true})
		}
	}()
	if !s.state.Known() {
		return // the other choices couldn't be undone
	}
	pair := saveItem{label: "Use as a pair, with a " + tone(!s.t.Light) + " theme you choose", pick: true}
	if s.partner != nil {
		pair = saveItem{label: "Use as a pair with " + theme.CleanText(s.partner.Name), light: &s.t, dark: s.partner}
		if !s.t.Light {
			pair.light, pair.dark = s.partner, &s.t
		}
	}
	s.items = append(s.items, pair, slot(!s.t.Light))
}

func (s *saveMenu) Update(msg tea.Msg) (overlay, tea.Cmd) {
	switch msg := msg.(type) {
	case saveReadMsg:
		if msg.s != s || s.stage != saveReading {
			return s, nil
		}
		s.state, s.stage = msg.state, saveMenuOpen
		s.buildItems()
		if s.pair && len(s.items) > 1 && !s.items[1].keep {
			s.cur = 1
			if s.items[1].pick {
				s.openPicker()
				return s, nil
			}
		}
		return s, s.settle()
	case saveSettledMsg:
		if msg.s != s || msg.seq != s.seq {
			return s, nil
		}
		s.offer()
		return s, s.watch()
	case saveWatchMsg:
		if msg.s != s || msg.seq != s.seq || !s.ready {
			return s, nil
		}
		if s.waiting {
			if save.Taken(s.dir()) {
				return s, s.taken()
			}
			if time.Since(s.offered) > refreshAfter {
				s.offer()
			}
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
		return s, s.m.after(askAfter, saveAskMsg{s})
	case saveAskMsg:
		if msg.s == s && s.stage == saveFinished {
			return s, tea.RequestBackgroundColor
		}
	case tea.BackgroundColorMsg:
		if s.stage == saveFinished && s.original {
			s.compareMode(msg.Color)
		}
	case tea.PasteMsg:
		if s.stage == savePicking {
			s.filter(s.query + msg.Content)
		}
	case tea.KeyPressMsg:
		return s, s.key(msg)
	}
	return s, nil
}

func (s *saveMenu) key(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	// Rex may have taken the step a moment before this key arrived.
	if s.waiting && save.Taken(s.dir()) {
		return s.taken()
	}
	switch s.stage {
	case saveFinished:
		return s.close()
	case savePicking:
		return s.pickKey(k, msg.Key().Text)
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
			s.offer() // the offer must always match the highlight
			return nil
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
	case s.stage == saveMenuOpen && s.ready && s.items[s.cur].pick:
		s.openPicker()
		return nil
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

func (s *saveMenu) withdraw() {
	s.ready, s.waiting = false, false
	s.seq++
	save.ClearPending(s.dir()) // it goes stale by itself if this fails
}

// offer puts the highlighted choice, or the next step, up for the next Enter.
func (s *saveMenu) offer() {
	s.ready = true
	if s.stage == saveMenuOpen {
		it := s.items[s.cur]
		if it.pick || it.keep {
			s.waiting = false
			save.ClearPending(s.dir())
			return
		}
		step, err := save.Plan(s.dir(), s.state, it.light, it.dark)
		if err != nil {
			s.fail(err)
			return
		}
		s.step = step
	}
	if s.m.gate.closed.Load() {
		return
	}
	s.offered = time.Now()
	s.step.BlockID, s.step.Created = s.m.deps.BlockID, s.offered
	if s.m.deps.Loaded {
		if err := save.WritePending(s.dir(), s.step); err != nil {
			s.fail(err)
			return
		}
		s.waiting = true
	}
}

func (s *saveMenu) fail(err error) {
	s.withdraw()
	s.finish("Couldn't save: " + err.Error())
}

func (s *saveMenu) finish(lines ...string) { s.stage, s.lines = saveFinished, lines }

// taken checks what became of a step that the plugin took.
func (s *saveMenu) taken() tea.Cmd {
	s.ready, s.waiting = false, false
	s.seq++
	s.stage = saveWorking
	step, client := s.step, s.m.deps.Rex
	return func() tea.Msg {
		res, err := save.Confirm(context.Background(), client, step)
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
		if err := save.Apply(context.Background(), client, step); err != nil {
			return saveResultMsg{s, save.Result{}, err}
		}
		res, err := save.Confirm(context.Background(), client, step)
		if err == nil && res.Status == save.NeedsStep {
			step = *res.Next
			if err = save.Apply(context.Background(), client, step); err == nil {
				res, err = save.Confirm(context.Background(), client, step)
			}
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
	case s.step.WantLight != nil && s.step.WantDark != nil:
		return []string{"Added to Rex. Press Enter again to use the pair."}
	}
	return []string{"Added to Rex. Press Enter again to use it as your " + tone(s.step.WantLight != nil) + " theme."}
}

func (s *saveMenu) imported() bool {
	_, before := s.state.Find(s.t)
	return !before && len(s.step.Imports) > 0
}

// saved says so and lets the panes follow the new theme. Until they're
// reset, painted panes ignore it.
func (s *saveMenu) saved() tea.Cmd {
	light, dark := s.step.WantLight, s.step.WantDark
	switch {
	case s.step.PutsBack():
		s.finish("Your themes are back to what they were.", removal(s.t.Name))
	case light != nil && dark != nil:
		s.finish("Saved " + theme.CleanText(light.Name) + " as your light theme and " + theme.CleanText(dark.Name) + " as your dark theme.")
	default:
		s.finish("Saved " + theme.CleanText(s.t.Name) + " as your " + tone(light != nil) + " theme.")
	}
	recent := []*theme.Theme{light, dark}
	if s.t.Light {
		recent = []*theme.Theme{dark, light} // the one they chose goes on top
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), restoreLimit)
		defer cancel()
		err := s.m.gate.p.Restore(ctx)
		for _, t := range recent {
			if t != nil {
				if e := s.m.deps.Store.AddRecent(*t); e != nil {
					err = errors.Join(err, e)
				}
			}
		}
		return saveResetMsg{s, err}
	}
}

// compareMode explains why a theme that was just saved isn't showing.
func (s *saveMenu) compareMode(now color.Color) {
	light, dark := s.step.WantLight, s.step.WantDark
	if now == nil || (light == nil) == (dark == nil) {
		return
	}
	want := dark
	if light != nil {
		want = light
	}
	r, g, b, _ := now.RGBA()
	if (theme.RGB{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8)}) == want.Background {
		return
	}
	s.original = true
	s.lines = append(s.lines, "It isn't showing yet, so Rex is probably in "+tone(light == nil)+
		" mode. To switch, open the command palette and choose Color Scheme.")
}

func removal(name string) string {
	return "To remove " + theme.CleanText(name) + " from Rex, open Rex Settings > Themes, find it under Custom Themes, and choose Delete from its menu."
}

func (s *saveMenu) close() tea.Cmd {
	s.withdraw()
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

func (s *saveMenu) openPicker() {
	s.withdraw()
	s.stage = savePicking
	s.filter("")
}

func (s *saveMenu) filter(query string) {
	s.query, s.pick = cleanQuery(query), 0
	want := catalog.LightOnly
	if s.t.Light {
		want = catalog.DarkOnly
	}
	s.choices = s.m.deps.Catalog.Search(s.query, catalog.Filter{Tone: want})
	if s.query == "" { // popular ones first
		popular := s.m.deps.Catalog.Search("", catalog.Filter{Tone: want, Popular: true})
		listed := map[string]bool{}
		for _, t := range popular {
			listed[t.ID] = true
		}
		for _, t := range s.choices {
			if !listed[t.ID] {
				popular = append(popular, t)
			}
		}
		s.choices = popular
	}
	s.choices = append(s.m.ownThemes(s.query, want), s.choices...)
}

func (s *saveMenu) pickKey(k, text string) tea.Cmd {
	move := func(by int) { s.pick = max(0, min(s.pick+by, len(s.choices)-1)) }
	switch k {
	case "up":
		move(-1)
	case "down":
		move(1)
	case "pgup":
		move(-8)
	case "pgdown":
		move(8)
	case "backspace":
		q := []rune(s.query)
		s.filter(string(q[:max(0, len(q)-1)]))
	case "esc":
		if s.query != "" {
			s.filter("")
			return nil
		}
		s.stage = saveMenuOpen
		return s.settle()
	case "enter":
		if len(s.choices) == 0 {
			return nil
		}
		p := s.choices[s.pick]
		s.partner, s.stage, s.cur = &p, saveMenuOpen, 1
		s.buildItems()
		return s.settle()
	default:
		if text != "" {
			s.filter(s.query + text)
		}
	}
	return nil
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
		case s.items[s.cur].pick:
			say("Press Enter to choose the other theme.")
		case s.items[s.cur].keep:
			say("Press Enter to finish. Rex doesn't change.")
		default:
			say("Press Enter to save.")
		}
		if !s.state.Known() {
			say("HexRex couldn't read your current themes, so the other choices are off.")
		}
		if s.state.SameName(s.t) {
			say("Rex already has a different theme by this name, and will keep both. A new name avoids confusion. " + removal(s.t.Name))
		}
		if _, ok := s.state.Find(s.t); ok {
			say("This theme is already in Rex. " + removal(s.t.Name))
		}
	case savePicking:
		say("Choose a " + tone(!s.t.Light) + " theme. Type to search.")
		out = append(out, " / "+s.query)
		rows := max(1, h-len(out))
		top := max(0, s.pick-rows+1)
		for i := top; i < min(top+rows, len(s.choices)); i++ {
			row(i == s.pick, theme.CleanText(s.choices[i].Name))
		}
		if len(s.choices) == 0 {
			say("No themes match. Press Esc to clear.")
		}
	case saveNextStep:
		say(s.lines...)
	case saveFinished:
		say(s.lines...)
		out = append(out, "", " Press any key to go back.")
	}
	return strings.Join(out, "\n")
}

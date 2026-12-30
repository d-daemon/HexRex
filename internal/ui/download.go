package ui

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/theme"
)

const downloadedOrigin = "downloaded"

type (
	downloadedMsg struct {
		box    *downloadBox
		themes []theme.Theme
		err    error
	}
	removedMsg struct {
		t   theme.Theme
		err error
	}
)

// addOffers puts the download row at the end of the All tab, and of a search
// in the other catalog tabs.
func (m *model) addOffers() {
	for i := range m.tabs {
		id := m.tabs[i].ID
		if id != "popular" && id != "all" && id != "light" && id != "dark" {
			continue
		}
		m.tabs[i].Extra = func(query string) []actionRow {
			if m.deps.Download == nil || m.deps.Downloaded || id != "all" && query == "" {
				return nil
			}
			label := fmt.Sprintf("More themes: get %d extra themes", m.deps.Download.Offer().Themes)
			if m.deps.HasOld {
				label = "Update extra themes"
			}
			return []actionRow{{Label: label, Open: func() overlay { return &downloadBox{m: m} }}}
		}
	}
}

// downloadBox asks before anything uses the network, and reports how it went.
type downloadBox struct {
	m     *model
	busy  bool
	err   error
	retry bool
}

func (b *downloadBox) Update(msg tea.Msg) (overlay, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return b, nil
	}
	switch s := k.String(); {
	case s == "esc" || s == "n" && !b.busy:
		if b.busy {
			b.m.stopDownload()
			return b, func() tea.Msg { return closeOverlayMsg{Note: "Download canceled."} }
		}
		return b, func() tea.Msg { return closeOverlayMsg{} }
	case !b.busy && (s == "y" && b.err == nil || s == "r" && b.retry):
		return b, b.start()
	}
	return b, nil
}

func (b *downloadBox) start() tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	b.m.stopDownload = cancel
	b.busy, b.err, b.retry = true, nil, false
	d := b.m.deps.Download
	return func() tea.Msg {
		defer cancel()
		themes, err := d.Fetch(ctx)
		return downloadedMsg{b, themes, err}
	}
}

// downloaded runs in the update loop, so nothing else uses the catalog now.
func (m *model) downloaded(msg downloadedMsg) tea.Cmd {
	msg.box.busy = false
	if msg.err != nil {
		if m.overlay == overlay(msg.box) {
			msg.box.err = msg.err
			msg.box.retry = !errors.Is(msg.err, catalog.ErrContents) && !errors.Is(msg.err, catalog.ErrSaving)
		}
		return nil
	}
	m.deps.Catalog.Add(msg.themes)
	m.deps.Downloaded, m.deps.HasOld = true, false
	if m.overlay == overlay(msg.box) {
		m.overlay = nil
	}
	m.note = fmt.Sprintf("Added %d themes.", len(msg.themes))
	m.reload()
	return m.find(m.current.ID, 0)
}

func downloadProblem(err error) string {
	switch {
	case errors.Is(err, catalog.ErrGone):
		return "This download is no longer available. Updating HexRex may fix it."
	case errors.Is(err, catalog.ErrMismatch):
		return "The file didn't match what HexRex expects, so it wasn't used."
	case errors.Is(err, catalog.ErrContents):
		return "The download had unexpected contents, so it wasn't used."
	case errors.Is(err, catalog.ErrSaving):
		return theme.CleanText(strings.Replace(err.Error(), "couldn't", "Couldn't", 1))
	}
	return "Couldn't reach GitHub. Your other themes still work."
}

func (b *downloadBox) View(w, h int) string {
	o := b.m.deps.Download.Offer()
	if b.err != nil {
		text := downloadProblem(b.err)
		if b.retry {
			text += " r retry"
		}
		return "\n " + strings.Join(wrap(text, w-2), "\n ")
	}
	if b.busy {
		return "\n Downloading… Esc cancels."
	}
	from := o.URL
	if u, err := url.Parse(o.URL); err == nil {
		from, _, _ = strings.Cut(u.Host+u.Path, "/releases/")
	}
	dir := o.Dir
	if home, err := os.UserHomeDir(); err == nil {
		if rest, ok := strings.CutPrefix(dir, home+"/"); ok {
			dir = "~/" + rest
		}
	}
	lines := []string{" " + style(bold, fmt.Sprintf("Download %d extra themes?", o.Themes)), "",
		" What    themes that aren't built in",
		" From    " + theme.CleanText(from),
		fmt.Sprintf(" Size    %d KB", (o.Bytes+999)/1000),
		" Saved   " + theme.CleanText(dir), ""}
	for _, l := range wrap(`Most have no confirmed license. They'll be marked "license unknown".`, w-2) {
		lines = append(lines, " "+l)
	}
	if h > len(lines)+1 {
		lines = append(lines, "")
	}
	return strings.Join(append(lines, " y download   n cancel"), "\n")
}

// deletable reports whether HexRex has its own downloaded copy of a theme.
func (m *model) deletable(t theme.Theme) bool {
	have, ok := m.deps.Catalog.ByID(t.ID)
	return ok && have.Origin == downloadedOrigin && m.deps.Download != nil
}

// deleteBox asks before deleting a downloaded theme.
type deleteBox struct {
	m    *model
	t    theme.Theme
	busy bool
}

func (b *deleteBox) Update(msg tea.Msg) (overlay, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok || b.busy {
		return b, nil
	}
	switch k.String() {
	case "esc", "n":
		return b, func() tea.Msg { return closeOverlayMsg{} }
	case "y":
		b.busy = true
		return b, func() tea.Msg { return removedMsg{b.t, b.m.deps.Download.Remove(b.t.ID)} }
	}
	return b, nil
}

func (b *deleteBox) View(w, _ int) string {
	name := theme.CleanText(b.t.Name)
	text := []string{"Delete " + name + " from HexRex?", "",
		"If it's a favorite, or saved in Rex, it stays there. Downloading the extra themes again brings it back.", "", "y delete   n cancel"}
	var out []string
	for _, t := range text {
		out = append(out, wrap(t, w-2)...)
	}
	return " " + strings.Join(out, "\n ")
}

func (m *model) removed(msg removedMsg) tea.Cmd {
	m.overlay = nil
	if msg.err != nil {
		m.note = "Couldn't delete it: " + msg.err.Error()
		return nil
	}
	m.deps.Catalog.Drop(msg.t.ID)
	m.deps.Downloaded, m.deps.HasOld = false, true // another download brings it back
	m.note = "Deleted " + theme.CleanText(msg.t.Name) + "."
	m.reload()
	return m.find(m.current.ID, m.cur)
}

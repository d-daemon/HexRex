package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/mine"
	"github.com/d-daemon/hexrex/internal/save"
	"github.com/d-daemon/hexrex/internal/theme"
)

const maxName = 60

// addMine adds the user's own themes: a tab, and their newest versions in
// the favorites and recent themes.
func (m *model) addMine() {
	lib := m.deps.Mine
	if lib == nil {
		return
	}
	for i := range m.tabs {
		if id := m.tabs[i].ID; id != favoritesTab && id != "recent" {
			continue
		}
		stored := m.tabs[i].Themes
		m.tabs[i].Themes = func(q string) []theme.Theme {
			all := stored("")
			for i, t := range all {
				if t.Origin != theme.Mine {
					continue
				}
				if e, ok := lib.Saved(t.ID); ok {
					all[i] = e.Theme()
				}
			}
			return darkFirst(catalog.Match(all, q))
		}
	}
	m.tabs = append(m.tabs, tab{
		ID: mineTab, Title: "Mine",
		Themes: func(q string) []theme.Theme {
			var all []theme.Theme
			for _, e := range lib.List() {
				all = append(all, e.Theme())
			}
			return catalog.Match(all, q)
		},
		Extra: func(string) []actionRow {
			return []actionRow{{Label: "New theme", Open: func() overlay { return newStartMenu(m) }}}
		},
	})
}

func (m *model) isOwnTab() bool { return m.tabs[m.active].ID == mineTab }

// own returns the highlighted theme if the user made it.
func (m *model) own() (mine.Entry, bool) {
	t, ok := m.selected()
	if !ok || m.deps.Mine == nil || t.Origin != theme.Mine {
		return mine.Entry{}, false
	}
	return m.deps.Mine.Get(t.ID)
}

func (m *model) isDraft(id string) bool {
	if m.deps.Mine == nil {
		return false
	}
	e, ok := m.deps.Mine.Get(id)
	return ok && e.Draft
}

// ownThemes are the finished themes of one tone.
func (m *model) ownThemes(query string, want catalog.Tone) []theme.Theme {
	if m.deps.Mine == nil {
		return nil
	}
	var out []theme.Theme
	for _, e := range m.deps.Mine.List() {
		if e, ok := m.deps.Mine.Saved(e.ID); ok {
			if t := e.Theme(); t.Light == (want == catalog.LightOnly) {
				out = append(out, t)
			}
		}
	}
	return catalog.Match(out, query)
}

// usedInRex reports whether HexRex saved a theme to Rex before.
func (m *model) usedInRex(id string) (theme.Theme, bool) {
	for _, t := range m.deps.Store.Recents() {
		if t.ID == id {
			return t, true
		}
	}
	return theme.Theme{}, false
}

var numbered = regexp.MustCompile(`^(.*\S) ([0-9]{1,4})$`)

// freeName adds a number to a name if one of the user's other themes has it.
func (m *model) freeName(name, exceptID string) string {
	used := map[string]bool{}
	for _, e := range m.deps.Mine.List() {
		if e.ID != exceptID {
			used[e.Name] = true
		}
	}
	base := name
	if parts := numbered.FindStringSubmatch(name); parts != nil {
		base = parts[1]
	}
	for n := 2; used[name]; n++ {
		name = fmt.Sprintf("%s %d", base, n)
	}
	return name
}

// nextName is the next free number after a name, such as "My Theme 2".
func (m *model) nextName(name string) string {
	base, n := name, 1
	if parts := numbered.FindStringSubmatch(name); parts != nil {
		base = parts[1]
		n, _ = strconv.Atoi(parts[2])
	}
	return m.freeName(fmt.Sprintf("%s %d", base, n+1), "")
}

func (m *model) renameBox(e mine.Entry) overlay {
	b := &input{title: "Rename " + e.Name, value: e.Name, limit: maxName}
	if _, ok := m.usedInRex(e.ID); ok {
		b.text = says("This changes the name in HexRex. Rex keeps the old one.")
	}
	b.accept = func(name string) (overlay, tea.Cmd, string) {
		if theme.CleanText(name) == "" {
			return nil, nil, "A theme needs a name."
		}
		if err := m.deps.Mine.Rename(e.ID, name); err != nil {
			return nil, nil, "Couldn't rename it: " + err.Error()
		}
		next, cmd := closeWith(b, "Renamed.")
		return next, cmd, ""
	}
	return b
}

func (m *model) deleteOwnBox(e mine.Entry) overlay {
	b := &box{m: m, title: "Delete " + e.Name + " from HexRex?"}
	b.text = says("This can't be undone.")
	if _, ok := m.usedInRex(e.ID); ok {
		b.text = says("This can't be undone. Rex keeps its copy. " + removal(e.Name))
	}
	del := func(remove func(string) error, note string) action {
		return func() (overlay, tea.Cmd) {
			if err := remove(e.ID); err != nil {
				note = "Couldn't delete it: " + err.Error()
			}
			return closeWith(b, note)
		}
	}
	b.rows = []boxRow{{key: "y", label: "Delete it", do: del(m.deps.Mine.Delete, "Deleted "+e.Name+".")}}
	if _, saved := m.deps.Mine.Saved(e.ID); saved && e.Draft {
		b.rows = append(b.rows, boxRow{key: "u", label: "Delete only the unfinished changes", do: del(m.deps.Mine.DeleteDraft, "Back to the saved version.")})
	}
	b.rows = append(b.rows, boxRow{key: "n", label: "Cancel", do: func() (overlay, tea.Cmd) { return closeWith(b, "") }})
	return b
}

// exportBox asks where to write a Ghostty file. It returns to back, or to the
// list if that's nil.
func (m *model) exportBox(e mine.Entry, back overlay) overlay {
	var leave action
	if back != nil {
		leave = to(back)
	}
	b := &input{title: "Export " + e.Name, value: "~/Downloads/" + save.FileName(e.Theme()), limit: 1000, back: leave}
	b.text = says("Writes a theme file that Rex, Ghostty and others can use.")
	b.accept = func(s string) (overlay, tea.Cmd, string) {
		path, problem := exportPath(s, save.FileName(e.Theme()))
		if problem != "" {
			return nil, nil, problem
		}
		done := &box{m: m, title: "Exported", text: says(theme.CleanText(e.Name)+" is now in:", path), back: leave}
		err := mine.Export(e, path, false)
		if errors.Is(err, mine.ErrExists) {
			ask := &box{m: m, title: "Replace this file?", text: says(path), back: to(b)}
			ask.rows = []boxRow{{key: "y", label: "Replace it", do: func() (overlay, tea.Cmd) {
				if err := mine.Export(e, path, true); err != nil {
					b.problem = exportProblem(err)
					return b, nil
				}
				return done, nil
			}}, {key: "n", label: "Cancel", do: to(b)}}
			return ask, nil, ""
		}
		if err != nil {
			return nil, nil, exportProblem(err)
		}
		return done, nil, ""
	}
	return b
}

func exportPath(s, name string) (path, problem string) {
	s = strings.TrimSpace(s)
	if rest, ok := strings.CutPrefix(s, "~"); ok && (rest == "" || rest[0] == '/') {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "Couldn't find your home folder. Type the full path."
		}
		s = home + rest
	}
	if !filepath.IsAbs(s) {
		return "", "Start the path with / or ~/."
	}
	if info, err := os.Stat(s); err == nil && info.IsDir() {
		s = filepath.Join(s, name)
	}
	return filepath.Clean(s), ""
}

func exportProblem(err error) string {
	if errors.Is(err, fs.ErrNotExist) {
		return "That folder doesn't exist."
	}
	return "Couldn't export it: " + err.Error()
}

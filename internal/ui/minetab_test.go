package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/d-daemon/hexrex/internal/builder"
	"github.com/d-daemon/hexrex/internal/mine"
	"github.com/d-daemon/hexrex/internal/theme"
)

func (x *saver) keep(name string, at int64, draft bool) mine.Entry {
	x.t.Helper()
	e := mine.Entry{ID: mine.NewID(), Name: name, Palette: startPalette(), AutoFill: true, Updated: time.Unix(at, 0)}
	save := x.deps.Mine.Save
	if draft {
		save = x.deps.Mine.SaveDraft
	}
	if err := save(e); err != nil {
		x.t.Fatal(err)
	}
	return e
}

func (x *saver) openMine() *saver {
	x.keys("shift+tab") // the last tab
	x.want("tab", x.tab(), mineTab)
	return x
}

func TestMineTab(t *testing.T) {
	x := newMaker(t)
	x.openMine().sees("Nothing here yet.")
	x.sees("> New theme")
	x.keys("enter").sees("Pick a few colors")
	x.keys("esc")

	a, b := x.keep("Alpha", 10, false), x.keep("Beta", 20, true)
	x.keys("tab", "shift+tab")
	x.want("newest first", x.listed(), b.ID+" "+a.ID)
	x.sees("Mine 2")
	x.sees("Beta (draft)")
	x.lacks("Alpha (draft)")
	x.sees("Made by you")
	x.sees("New theme")
	x.keys("/").typeText("alp")
	x.want("search", x.listed(), a.ID)
	x.keys("esc", "home")

	x.keys("enter") // a draft opens in the editor
	x.want("editor", x.ed().entry.Name, "Beta")
	x.keys("esc", "end", "up", "s").sees("> Set as current theme")
	x.keys("esc", "e")
	x.want("editor", x.ed().entry.Name, "Alpha")
	x.keys("esc")

	for i, tb := range x.tabs {
		if tb.ID == "all" && x.counts[i] != len(testThemes()) {
			t.Error("own themes must not be counted in All")
		}
	}
	if err := x.st.SetLastTab(mineTab); err != nil {
		t.Fatal(err)
	}
	if m := newModel(x.deps, &gate{p: x.fake}); m.tabs[m.active].ID != mineTab {
		t.Error("the tab wasn't remembered")
	}
}

func TestRenameAndDelete(t *testing.T) {
	x := newMaker(t)
	a := x.keep("Alpha", 10, false)
	x.openMine().keys("home", "f", "R")
	for range 5 {
		x.keys("backspace")
	}
	x.typeText("Gamma").keys("enter").sees("Renamed.")
	x.sees("> Gamma")
	x.keys("shift+tab", "shift+tab") // favorites
	x.want("tab", x.tab(), favoritesTab)
	x.sees("Gamma")

	x.openTab(len(x.tabs) - 1)
	x.keys("d").sees("Delete Gamma from HexRex?")
	x.keys("n")
	if _, ok := x.deps.Mine.Get(a.ID); !ok {
		t.Fatal("no should keep it")
	}
	changed := a
	changed.Palette = a.Palette.With(builder.Red, rgb("ff0000"))
	x.deps.Mine.SaveDraft(changed)
	x.st.AddRecent(a.Theme())
	x.keys("d").sees("Rex keeps its copy.")
	x.keys("u").sees("Back to the saved version.")
	if e, ok := x.deps.Mine.Get(a.ID); !ok || e.Draft {
		t.Error("only the draft should be gone")
	}
	x.keys("d", "y").sees("Deleted Gamma.")
	x.want("list", x.listed(), "")
	// Keys for own themes do nothing on others.
	x.openTab(0)
	for _, k := range []string{"R", "d", "x"} {
		if x.keys(k); x.overlay != nil {
			t.Errorf("%s opened %T", k, x.overlay)
		}
	}
}

func TestExportKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	x := newMaker(t)
	a := x.keep("Night/Shift", 10, false)
	x.openMine().keys("home", "x").sees("~/Downloads/Night-Shift")
	x.keys("enter").sees("That folder doesn't exist.")
	if _, err := os.Stat(filepath.Join(home, "Downloads")); err == nil {
		t.Fatal("it made a folder")
	}
	path := filepath.Join(home, "Downloads", "Night-Shift")
	os.Mkdir(filepath.Dir(path), 0o700)
	x.keys("enter").sees("Exported")
	x.keys("esc", "x", "enter").sees("Replace this file?")
	before, _ := os.ReadFile(path)
	os.WriteFile(path, []byte("mine"), 0o600)
	x.keys("n")
	if now, _ := os.ReadFile(path); string(now) != "mine" {
		t.Error("no should leave the file alone")
	}
	x.keys("enter", "y").sees("Exported")
	if now, _ := os.ReadFile(path); string(now) != string(before) {
		t.Error("it wasn't replaced")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if got, err := theme.ParseGhostty("x", f); err != nil || builder.FromTheme(got).Colors != a.Palette.Colors {
		t.Error("the file has other colors", err)
	}
	for in, want := range map[string]string{"x": "", "~x/y": "", "~": home + "/N", "~/a/../b": home + "/b", home: home + "/N", " /q/r ": "/q/r"} {
		if got, problem := exportPath(in, "N"); got != want || (problem == "") != (want != "") {
			t.Errorf("%q: %q %q", in, got, problem)
		}
	}
	// From the editor, it goes back there.
	x.keys("esc", "e", "x", "esc")
	x.ed()
}

func TestNextName(t *testing.T) {
	x := newMaker(t)
	x.keep("Taken 2", 1, false)
	for in, want := range map[string]string{"Taken": "Taken 3", "Taken 2": "Taken 3", "New": "New 2", "2": "2 2"} {
		x.want(in, x.nextName(in), want)
	}
}

// Looking up the user's own themes must not undo the order of these lists.
func TestSearchKeepsDarkFirst(t *testing.T) {
	x := newMaker(t)
	for _, th := range []theme.Theme{made("old-birch", "Old Birch", false, 0), made("birch", "Birch", true, 0)} {
		if _, err := x.st.ToggleFavorite(th); err != nil {
			t.Fatal(err)
		}
		if err := x.st.AddRecent(th); err != nil {
			t.Fatal(err)
		}
	}
	x.keys("/").typeText("birch")
	for _, id := range []string{favoritesTab, "recent"} {
		x.want(id, x.open(id).listed(), "old-birch birch")
	}
}

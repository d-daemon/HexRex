package mine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/d-daemon/hexrex/internal/builder"
	"github.com/d-daemon/hexrex/internal/store"
	"github.com/d-daemon/hexrex/internal/theme"
)

func entry(t *testing.T, name string, at int64) Entry {
	t.Helper()
	p, _, err := builder.Start(theme.RGB{R: 0x1a, G: 0x1b, B: 0x26}, []theme.RGB{{R: 0x7a, G: 0xa2, B: 0xf7}})
	if err != nil {
		t.Fatal(err)
	}
	return Entry{ID: NewID(), Name: name, Palette: p, AutoFill: true, BasedOn: "Nord", Updated: time.Unix(at, 0)}
}

func open(t *testing.T, dir string) *Library {
	t.Helper()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func listed(l *Library) string {
	var out []string
	for _, e := range l.List() {
		n := e.Name
		if e.Draft {
			n += "*"
		}
		out = append(out, n)
	}
	return strings.Join(out, " ")
}

func TestLibrary(t *testing.T) {
	dir := t.TempDir()
	l := open(t, dir)
	if got := listed(l); got != "" {
		t.Error(got)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Error("only looking made files")
	}
	a, b := entry(t, "A", 10), entry(t, "B", 20)
	ok(t, l.Save(a))
	ok(t, l.Save(b))
	changed := a
	changed.Name, changed.Updated = "A2", time.Unix(30, 0)
	changed.Palette = a.Palette.With(builder.Red, theme.RGB{R: 255})
	ok(t, l.SaveDraft(changed))

	for range 2 {
		if got := listed(l); got != "A2* B" {
			t.Errorf("listed %q", got)
		}
		changed.Draft = true
		if got, _ := l.Get(a.ID); got != changed {
			t.Errorf("got %+v\nwant %+v", got, changed)
		}
		if got, _ := l.Saved(a.ID); got != a {
			t.Errorf("got %+v\nwant %+v", got, a)
		}
		l = open(t, dir)
	}
	for path, mode := range map[string]os.FileMode{"mine": 0o700, "mine/drafts": 0o700, "mine/" + a.ID + ".json": 0o600, "mine/drafts/" + a.ID + ".json": 0o600} {
		if info, err := os.Stat(filepath.Join(dir, path)); err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: %v %v", path, info, err)
		}
	}

	ok(t, l.DeleteDraft(a.ID))
	if got := listed(l); got != "B A" {
		t.Errorf("listed %q", got)
	}
	ok(t, l.SaveDraft(changed))
	ok(t, l.Rename(a.ID, "B"))
	if got := listed(l) + ", " + listed(open(t, dir)); got != "B* B, B* B" {
		t.Errorf("listed %q", got)
	}
	ok(t, l.Save(changed))
	if got := listed(open(t, dir)); got != "A2 B" {
		t.Errorf("saving should remove the draft: %q", got)
	}
	ok(t, l.SaveDraft(changed))
	ok(t, l.Delete(a.ID))
	ok(t, l.Delete(a.ID))
	if got := listed(l) + ", " + listed(open(t, dir)); got != "B, B" {
		t.Errorf("listed %q", got)
	}
	if l.Rename(a.ID, "x") == nil || l.Rename(b.ID, " \x1b ") == nil {
		t.Error("renamed something it shouldn't")
	}
	e := entry(t, "Bad\x1b]11;red\x07", 1)
	ok(t, l.Save(e))
	if got, _ := l.Get(e.ID); got.Name != theme.CleanText(e.Name) || got.Theme().ID != e.ID || got.Theme().Origin != "mine" {
		t.Errorf("%+v", got)
	}
}

func TestRefusedIDs(t *testing.T) {
	dir := t.TempDir()
	l := open(t, dir)
	for _, id := range []string{"", "../x", "mine-", "mine-0123456789ABCDEF", "mine-0123456789abcdef/../../x", "mine-0123456789abcdef0", "nord"} {
		e := entry(t, "X", 1)
		e.ID = id
		if l.Save(e) == nil || l.SaveDraft(e) == nil || l.Delete(id) == nil || l.DeleteDraft(id) == nil {
			t.Errorf("%q was accepted", id)
		}
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("files appeared: %v", left)
	}
}

func TestDamagedFiles(t *testing.T) {
	dir := t.TempDir()
	l := open(t, dir)
	good := entry(t, "Good", 1)
	ok(t, l.Save(good))
	text, err := encode(entry(t, "Bad", 2))
	ok(t, err)
	id := strings.Split(string(text), `"`)[5]
	path := filepath.Join(dir, "mine", id+".json")
	for name, bad := range map[string]string{
		"not JSON": "{", "empty": "", "large": strings.Repeat(" ", maxFile+1),
		"version":  strings.Replace(string(text), `"version": 1`, `"version": 0`, 1),
		"other ID": strings.Replace(string(text), id, "mine-0000000000000000", 1),
		"path":     strings.Replace(string(text), id, "../../x", 1),
		"hex":      strings.Replace(string(text), "#1a1b26", "#1a1b2g", 1),
		"missing":  strings.Replace(string(text), "    \"#7aa2f7\",\n", "", 1),
		"locked":   strings.Replace(string(text), `"locked": [`, `"locked": [ 22,`, 1),
		"negative": strings.Replace(string(text), `"locked": [`, `"locked": [ -1,`, 1),
		"seed":     strings.Replace(string(text), `"seed": 4`, `"seed": 5`, 1),
		"far seed": strings.Replace(string(text), `"seed": 4`, `"seed": 400`, 1),
		"no name":  strings.Replace(string(text), `"Bad"`, `"\u001b"`, 1),
	} {
		if bad == string(text) {
			t.Fatalf("%s: nothing was damaged", name)
		}
		ok(t, os.WriteFile(path, []byte(bad), 0o600))
		l := open(t, dir)
		aside, err := os.ReadFile(path + ".damaged")
		if listed(l) != "Good" || len(l.Damaged()) != 1 || err != nil || string(aside) != bad {
			t.Errorf("%s: %q, %v, %v", name, listed(l), l.Damaged(), err)
		}
		os.Remove(path + ".damaged")
		if again := open(t, dir); len(again.Damaged()) != 0 {
			t.Errorf("%s: still complains", name)
		}
	}
	ok(t, os.WriteFile(filepath.Join(dir, "mine", "notes.json"), []byte("x"), 0o600))
	ok(t, os.Symlink("/etc/hosts", path))
	if l := open(t, dir); listed(l) != "Good" || len(l.Damaged()) != 0 {
		t.Errorf("%q %v", listed(l), l.Damaged())
	}
}

func TestExport(t *testing.T) {
	dir := t.TempDir()
	e := entry(t, "Mine", 1)
	path := filepath.Join(dir, "Mine")
	ok(t, Export(e, path, false))
	f, err := os.Open(path)
	ok(t, err)
	defer f.Close()
	got, err := theme.ParseGhostty("x", f)
	if err != nil || builder.FromTheme(got).Colors != e.Palette.Colors {
		t.Errorf("read back differently: %v", err)
	}
	before, _ := os.ReadFile(path)
	e.Palette.Colors[builder.Red] = theme.RGB{R: 1}
	if err := Export(e, path, false); !errors.Is(err, ErrExists) {
		t.Errorf("overwrote a file: %v", err)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Error("the file changed")
	}
	ok(t, Export(e, path, true))
	if after, _ := os.ReadFile(path); string(after) == string(before) {
		t.Error("the file should have changed")
	}
	ok(t, os.Symlink(path, filepath.Join(dir, "link")))
	for _, bad := range []string{dir, filepath.Join(dir, "link"), filepath.Join(dir, "no", "folder")} {
		if Export(e, bad, true) == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "no")); err == nil {
		t.Error("it made a folder")
	}
}

func TestDamagedFileThatCannotBeMoved(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "mine")
	ok(t, os.Mkdir(folder, 0o700))
	ok(t, os.WriteFile(filepath.Join(folder, NewID()+".json"), []byte("{"), 0o600))
	ok(t, os.Chmod(folder, 0o500))
	defer os.Chmod(folder, 0o700)
	l, err := Open(dir)
	if err == nil {
		t.Error("the problem wasn't reported")
	}
	if len(l.Damaged()) != 0 {
		t.Errorf("names a file that doesn't exist: %v", l.Damaged())
	}
}

func TestExportKeepsPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Mine")
	e := entry(t, "Mine", 1)
	ok(t, Export(e, path, false))
	for _, mode := range []os.FileMode{0o644, 0o640} {
		ok(t, os.Chmod(path, mode))
		ok(t, Export(e, path, true))
		info, err := os.Stat(path)
		ok(t, err)
		if info.Mode().Perm() != mode {
			t.Errorf("%v became %v", mode, info.Mode().Perm())
		}
	}
}

func TestNewerFilesAreLeftAlone(t *testing.T) {
	dir := t.TempDir()
	l := open(t, dir)
	e := entry(t, "Mine", 1)
	ok(t, l.Save(e))
	ok(t, l.SaveDraft(e))
	path := filepath.Join(dir, "mine", "drafts", e.ID+".json")
	newer := `{"version": 2, "colors": {"new": "shape"}}`
	ok(t, os.WriteFile(path, []byte(newer), 0o600))
	l = open(t, dir)
	if l.Newer() != 1 || len(l.Damaged()) != 0 || listed(l) != "Mine" {
		t.Errorf("%d newer, %v damaged, %q", l.Newer(), l.Damaged(), listed(l))
	}
	for name, err := range map[string]error{"save": l.Save(e), "draft": l.SaveDraft(e), "rename": l.Rename(e.ID, "x"), "delete": l.Delete(e.ID)} {
		if !errors.Is(err, store.ErrNewer) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if b, _ := os.ReadFile(path); string(b) != newer || listed(open(t, dir)) != "Mine" {
		t.Errorf("the files changed: %q", b)
	}
}

func TestDamagedCopiesAreAllKept(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mine", NewID()+".json")
	ok(t, os.Mkdir(filepath.Dir(path), 0o700))
	for _, text := range []string{"first", "second"} {
		ok(t, os.WriteFile(path, []byte(text), 0o600))
		aside := open(t, dir).Damaged()
		if len(aside) != 1 {
			t.Fatal(aside)
		}
		if b, _ := os.ReadFile(aside[0]); string(b) != text {
			t.Errorf("%s holds %q", aside[0], b)
		}
	}
	if b, _ := os.ReadFile(path + ".damaged"); string(b) != "first" {
		t.Errorf("the first copy is now %q", b)
	}
}

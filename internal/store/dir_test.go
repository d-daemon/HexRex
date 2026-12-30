package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/d-daemon/hexrex/internal/theme"
)

// sample returns a theme with every field set.
func sample(id string) theme.Theme {
	t := theme.Theme{
		ID: id, Name: "Example " + id, Light: true,
		Background: theme.RGB{R: 1, G: 2, B: 3}, Foreground: theme.RGB{R: 4}, Cursor: theme.RGB{G: 5}, CursorText: theme.RGB{B: 6},
		SelectionBG: theme.RGB{R: 7}, SelectionFG: theme.RGB{G: 8},
		Extra: map[int]theme.RGB{16: {R: 9}, 255: {B: 250}}, License: "MIT", Author: "Example Author",
		SourceURL: "https://example.com", PairID: "pair", Rank: 3, Origin: "builtin",
	}
	for i := range t.ANSI {
		t.ANSI[i] = theme.RGB{R: uint8(i), G: 100, B: 255}
	}
	return t
}

func open(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func mode(t *testing.T, path string) os.FileMode {
	t.Helper()
	i, err := os.Stat(path)
	must(t, err)
	return i.Mode().Perm()
}

func files(t *testing.T, dir string) []string {
	t.Helper()
	e, err := os.ReadDir(dir)
	must(t, err)
	out := []string{}
	for _, f := range e {
		out = append(out, f.Name())
	}
	return out
}

func TestFolderChoice(t *testing.T) {
	home := t.TempDir()
	for _, tc := range []struct{ name, arg, own, xdg, want string }{
		{"argument", "/some/dir", "/own", "/xdg", "/some/dir"},
		{"own variable", "", "/own", "/xdg", "/own"},
		{"XDG", "", "", "/xdg", "/xdg/hexrex"},
		{"home", "", "", "", home + "/.local/state/hexrex"},
		{"relative XDG", "", "", "xdg", home + "/.local/state/hexrex"},
	} {
		t.Setenv("HOME", home)
		t.Setenv("HEXREX_STATE_DIR", tc.own)
		t.Setenv("XDG_STATE_HOME", tc.xdg)
		if got := open(t, tc.arg).Dir(); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	t.Setenv("HEXREX_STATE_DIR", "relative")
	if _, err := Open(""); err == nil || !strings.Contains(err.Error(), "HEXREX_STATE_DIR") {
		t.Errorf("a relative HEXREX_STATE_DIR gave %v", err)
	}
	if got := files(t, home); len(got) != 0 {
		t.Errorf("Open created %v", got)
	}
}

func TestModes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	s := open(t, dir)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("Open created the folder")
	}
	must(t, s.SetLastTab("all"))
	unlock, err := s.Lock()
	must(t, err)
	defer unlock()
	for path, want := range map[string]os.FileMode{dir: 0o700, filepath.Join(dir, "state.json"): 0o600, filepath.Join(dir, "lock"): 0o600} {
		if got := mode(t, path); got != want {
			t.Errorf("%s has mode %o, want %o", path, got, want)
		}
	}

	shared := t.TempDir()
	must(t, os.Chmod(shared, 0o755))
	must(t, open(t, shared).SetLastTab("all"))
	if got := mode(t, shared); got != 0o755 {
		t.Errorf("changed the mode of an existing folder to %o", got)
	}
}

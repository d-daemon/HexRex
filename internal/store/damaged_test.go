package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, dir string, b []byte) string {
	t.Helper()
	path := filepath.Join(dir, "state.json")
	must(t, os.WriteFile(path, b, 0o600))
	return path
}

func stored(t *testing.T, edit func(m map[string]any), names ...string) []byte {
	t.Helper()
	dir := t.TempDir()
	s := open(t, dir)
	for _, n := range names {
		_, err := s.ToggleFavorite(sample(n))
		must(t, err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "state.json"))
	must(t, err)
	var m map[string]any
	must(t, json.Unmarshal(b, &m))
	edit(m)
	b, err = json.Marshal(m)
	must(t, err)
	return b
}

func favorite(m map[string]any, i int) map[string]any {
	return m["favorites"].([]any)[i].(map[string]any)
}

func TestDamagedFiles(t *testing.T) {
	for name, b := range map[string][]byte{
		"empty":           {},
		"half":            []byte(`{"version": 1, "favor`),
		"random":          {0, 255, 3, 9, 200},
		"huge":            append([]byte(`{"version":1}`), bytes.Repeat([]byte(" "), 16<<20)...),
		"unknown version": []byte(`{"version": -1, "last_tab": "all"}`),
		"no version":      []byte(`{"last_tab": "all"}`),
		"extra text":      []byte(`{"version": 1} {}`),
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := put(t, dir, b)
			s := open(t, dir)
			if len(s.Favorites()) != 0 || s.LastTab() != "" || s.Damaged() != "" {
				t.Error("not an empty store")
			}
			if now, _ := os.ReadFile(path); !bytes.Equal(now, b) {
				t.Fatal("Open changed the file")
			}
			unlock, err := s.Lock()
			must(t, err)
			defer unlock()
			moved, err := os.ReadFile(s.Damaged())
			must(t, err)
			if !bytes.Equal(moved, b) || !regexp.MustCompile(`/state\.json\.damaged-\d{8}-\d{6}$`).MatchString(s.Damaged()) {
				t.Errorf("moved to %q, %d bytes", s.Damaged(), len(moved))
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Error("the damaged file is still in place")
			}
			must(t, s.SetLastTab("works"))
			if open(t, dir).LastTab() != "works" {
				t.Error("the store doesn't work afterward")
			}
		})
	}
}

func TestOneBadTheme(t *testing.T) {
	for name, edit := range map[string]func(map[string]any){
		"color":     func(f map[string]any) { f["cursor"] = "blue" },
		"no color":  func(f map[string]any) { delete(f, "selection_fg") },
		"no ID":     func(f map[string]any) { f["id"] = "" },
		"15 colors": func(f map[string]any) { f["ansi"] = f["ansi"].([]any)[:15] },
		"extra key": func(f map[string]any) { f["extra"] = map[string]any{"15": "#000000"} },
		"extra word": func(f map[string]any) {
			f["extra"] = map[string]any{"x": "#000000"}
		},
		"wrong type": func(f map[string]any) { f["name"] = 5 },
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			b := stored(t, func(m map[string]any) { edit(favorite(m, 1)) }, "a", "b", "c", "d")
			put(t, dir, b)
			s := open(t, dir)
			must(t, s.SetLastTab("all")) // without Lock
			if got := ids(s.Favorites()); got != "d b a" {
				t.Errorf("kept %q", got)
			}
			if moved, _ := os.ReadFile(s.Damaged()); !bytes.Equal(moved, b) {
				t.Error("the original wasn't kept")
			}
			if again := open(t, dir); ids(again.Favorites()) != "d b a" || again.LastTab() != "all" {
				t.Error("the good themes weren't saved")
			}
		})
	}
}

func TestLockSavesTheGoodThemes(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, stored(t, func(m map[string]any) { favorite(m, 0)["cursor"] = "" }, "a", "b"))
	s := open(t, dir)
	unlock, err := s.Lock()
	must(t, err)
	unlock()
	if got := ids(open(t, dir).Favorites()); got != "a" {
		t.Errorf("after moving the file, a restart finds %q", got)
	}
}

func TestMovedNamesDiffer(t *testing.T) {
	dir := t.TempDir()
	now = func() time.Time { return time.Date(2026, 12, 30, 1, 2, 3, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })
	for i, want := range []string{"", "-2", "-3"} {
		put(t, dir, []byte{byte('a' + i)})
		s := open(t, dir)
		unlock, err := s.Lock()
		must(t, err)
		unlock()
		if got := filepath.Base(s.Damaged()); got != "state.json.damaged-20261230-010203"+want {
			t.Errorf("moved to %q", got)
		}
		if b, _ := os.ReadFile(s.Damaged()); string(b) != string(rune('a'+i)) {
			t.Errorf("wrong content %q", b)
		}
	}
}

func TestDamagedFileThatCannotMove(t *testing.T) {
	dir := t.TempDir()
	path := put(t, dir, []byte("broken"))
	s := open(t, dir)
	moveFile = func(from, to string) error { return os.ErrPermission }
	t.Cleanup(func() { moveFile = renameNew })
	if err := s.SetLastTab("all"); err == nil {
		t.Error("no error")
	}
	if b, _ := os.ReadFile(path); string(b) != "broken" || s.Damaged() != "" {
		t.Error("the damaged file was changed")
	}
}

func TestCleansStoredText(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, stored(t, func(m map[string]any) {
		m["last_tab"] = "a\x1bb"
		for _, k := range []string{"name", "author", "source_url", "license", "pair_id", "origin"} {
			favorite(m, 0)[k] = "x\x1b]0;y\x07" + k
		}
	}, "a"))
	s := open(t, dir)
	th := s.Favorites()[0]
	if strings.ContainsAny(s.LastTab()+th.Name+th.Author+th.SourceURL+th.License+th.PairID+th.Origin, "\x1b\x07") {
		t.Errorf("control characters in %+v", th)
	}
	long := "https://example.com/" + strings.Repeat("x", 200)
	put(t, dir, stored(t, func(m map[string]any) { favorite(m, 0)["source_url"] = long }, "a"))
	if got := open(t, dir).Favorites()[0].SourceURL; got != long {
		t.Errorf("a long link was cut to %q", got)
	}
}

func TestMissingAndUnreadable(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	unlock, err := s.Lock()
	must(t, err)
	unlock()
	if s.Damaged() != "" {
		t.Error("a missing file counts as damaged")
	}
	must(t, os.Mkdir(filepath.Join(dir, "state.json"), 0o700))
	if _, err := Open(dir); err == nil {
		t.Error("no error for a state.json that can't be read")
	}
}

func TestNewerFileIsLeftAlone(t *testing.T) {
	dir := t.TempDir()
	b := []byte(`{"version": 2, "favorites": {"a": "new shape"}}`)
	path := put(t, dir, b)
	s := open(t, dir)
	unlock, err := s.Lock()
	must(t, err)
	defer unlock()
	if _, err := s.ToggleFavorite(sample("a")); !errors.Is(err, ErrNewer) || !s.Newer() || s.Damaged() != "" {
		t.Errorf("%v, newer %v, damaged %q", err, s.Newer(), s.Damaged())
	}
	if now, _ := os.ReadFile(path); !bytes.Equal(now, b) {
		t.Errorf("the file became %q", now)
	}
}

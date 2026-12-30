package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/d-daemon/hexrex/internal/theme"
)

func ids(themes []theme.Theme) string {
	var out []string
	for _, t := range themes {
		out = append(out, t.ID)
	}
	return strings.Join(out, " ")
}

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	full, plain := sample("full"), sample("plain")
	plain.Extra = nil
	for _, th := range []theme.Theme{full, plain} {
		on, err := s.ToggleFavorite(th)
		must(t, err)
		if !on {
			t.Fatal("adding a favorite returned false")
		}
		must(t, s.AddRecent(th))
	}
	must(t, s.SetLastTab("light"))
	again := open(t, dir)
	want := []theme.Theme{plain, full}
	for what, got := range map[string][]theme.Theme{"favorites": again.Favorites(), "recents": again.Recents(), "in memory": s.Favorites()} {
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", what, got, want)
		}
	}
	if again.LastTab() != "light" {
		t.Errorf("LastTab = %q", again.LastTab())
	}
	b, err := os.ReadFile(filepath.Join(dir, "state.json"))
	must(t, err)
	if !strings.Contains(string(b), `"background": "#010203"`) || strings.Count(string(b), `"extra"`) != 2 {
		t.Errorf("unexpected file:\n%s", b)
	}
}

func TestGoldenFile(t *testing.T) {
	b, err := os.ReadFile("testdata/state-v1.json")
	must(t, err)
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "state.json"), b, 0o600))
	s := open(t, dir)
	want := sample("golden")
	if got := s.Favorites(); len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if s.LastTab() != "popular" || ids(s.Recents()) != "golden" {
		t.Errorf("last tab %q, recents %q", s.LastTab(), ids(s.Recents()))
	}
	// Writing the same state gives the same JSON.
	must(t, s.AddRecent(want))
	now, err := os.ReadFile(filepath.Join(dir, "state.json"))
	must(t, err)
	var x, y any
	must(t, json.Unmarshal(b, &x))
	must(t, json.Unmarshal(now, &y))
	if !reflect.DeepEqual(x, y) {
		t.Errorf("the format changed:\n%s", now)
	}
}

func TestResultsAreCopies(t *testing.T) {
	s := open(t, t.TempDir())
	mine := sample("a")
	_, err := s.ToggleFavorite(mine)
	must(t, err)
	must(t, s.AddRecent(mine))
	mine.Extra[16] = theme.RGB{G: 77}
	for _, get := range []func() []theme.Theme{s.Favorites, s.Recents} {
		got := get()
		got[0].Name = "changed"
		got[0].Extra[16] = theme.RGB{G: 77}
		if again := get(); !reflect.DeepEqual(again[0], sample("a")) {
			t.Errorf("the store changed: %+v", again[0])
		}
	}
}

func TestToggleFavorite(t *testing.T) {
	s := open(t, t.TempDir())
	for _, id := range []string{"a", "b", "c"} {
		on, err := s.ToggleFavorite(sample(id))
		if err != nil || !on {
			t.Fatal(on, err)
		}
	}
	recolored := sample("b")
	recolored.Background = theme.RGB{R: 200}
	on, err := s.ToggleFavorite(recolored)
	if err != nil || on || ids(s.Favorites()) != "c a" {
		t.Errorf("on %v, err %v, favorites %q", on, err, ids(s.Favorites()))
	}
}

func TestRecents(t *testing.T) {
	s := open(t, t.TempDir())
	for i := 0; i < 25; i++ {
		must(t, s.AddRecent(sample(fmt.Sprint(i))))
	}
	if got := s.Recents(); len(got) != 20 || got[0].ID != "24" || got[19].ID != "5" {
		t.Fatalf("recents: %s", ids(got))
	}
	again := sample("10")
	again.Background = theme.RGB{R: 200}
	must(t, s.AddRecent(again))
	if got := s.Recents(); len(got) != 20 || got[0].ID != "10" || got[0].Background.R != 200 || strings.Count(" "+ids(got)+" ", " 10 ") != 1 {
		t.Fatalf("recents: %s", ids(got))
	}
}

func TestRefusesThemesItCouldNotReadBack(t *testing.T) {
	s := open(t, t.TempDir())
	bad := sample("x")
	bad.Extra[3] = theme.RGB{}
	for _, th := range []theme.Theme{sample(""), bad} {
		if _, err := s.ToggleFavorite(th); err == nil {
			t.Error("ToggleFavorite accepted it")
		}
		if err := s.AddRecent(th); err == nil {
			t.Error("AddRecent accepted it")
		}
	}
	if len(s.Favorites())+len(s.Recents()) != 0 {
		t.Error("something was stored")
	}
}

func TestFailedWriteChangesNothing(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	_, err := s.ToggleFavorite(sample("a"))
	must(t, err)
	file := filepath.Join(dir, "state.json")
	must(t, os.Remove(file))
	must(t, os.MkdirAll(filepath.Join(file, "x"), 0o700))
	if _, err := s.ToggleFavorite(sample("b")); err == nil {
		t.Error("no error from ToggleFavorite")
	}
	if err := s.AddRecent(sample("b")); err == nil {
		t.Error("no error from AddRecent")
	}
	if err := s.SetLastTab("b"); err == nil {
		t.Error("no error from SetLastTab")
	}
	if ids(s.Favorites()) != "a" || len(s.Recents()) != 0 || s.LastTab() != "" {
		t.Error("memory and disk disagree")
	}
}

func TestSetLastTab(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	must(t, s.SetLastTab("all\x1b[31m"))
	if strings.Contains(s.LastTab(), "\x1b") || !strings.HasPrefix(s.LastTab(), "all") {
		t.Errorf("LastTab = %q", s.LastTab())
	}
	must(t, os.Remove(filepath.Join(dir, "state.json")))
	must(t, s.SetLastTab(s.LastTab()))
	if got := files(t, dir); len(got) != 0 {
		t.Errorf("an unchanged tab was written again: %v", got)
	}
}

func TestManyAtOnce(t *testing.T) {
	s := open(t, t.TempDir())
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 3 {
				if _, err := s.ToggleFavorite(sample(fmt.Sprint(i))); err != nil {
					t.Error(err)
				}
				s.Favorites()
				if err := s.AddRecent(sample(fmt.Sprint(i))); err != nil {
					t.Error(err)
				}
				s.Recents()
			}
		}()
	}
	wg.Wait()
	if n := len(s.Favorites()); n != 16 {
		t.Errorf("%d favorites, want 16", n)
	}
}

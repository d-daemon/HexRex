// Package store remembers favorites, recent themes and the last tab between
// runs, and stops two copies of HexRex from previewing at once.
package store

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/d-daemon/hexrex/internal/theme"
)

const maxRecents = 20

// What HexRex keeps in the state folder. "hexrex uninstall --purge" deletes
// only what it knows, so purgeList in internal/setup needs every name.
const (
	StateFile    = "state.json"
	LockFile     = "lock"
	PendingFile  = "pending.json"  // a save that the plugin may take
	EscFile      = "esc-goes-back" // tells the plugin what Esc does
	RecoveryFile = "recovery.json" // panes that show preview colors
	ThemesDir    = "themes"        // files for Rex to import
	DownloadsDir = "downloads"
	MineDir      = "mine"
)

// Store is safe for use by several goroutines.
//
// Take the lock before the first write and hold it until the program exits.
// Otherwise another copy of HexRex may overwrite the change.
type Store struct {
	dir string

	mu      sync.Mutex
	st      state
	broken  bool   // state.json is damaged and still in place
	movedTo string // where a damaged file went
}

type state struct {
	lastTab            string
	favorites, recents []theme.Theme
}

// Open reads the state folder, or the default one if dir is empty. It creates
// and changes nothing.
func Open(dir string) (*Store, error) {
	if dir == "" {
		var err error
		home, _ := os.UserHomeDir()
		if dir, err = DirFor(os.Getenv, home); err != nil {
			return nil, err
		}
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	s := &Store{dir: dir}
	if s.st, s.broken, err = load(s.file()); err != nil {
		return nil, err
	}
	return s, nil
}

// DirFor works out the state folder for an environment and a home folder.
func DirFor(getenv func(string) string, home string) (string, error) {
	if d := getenv("HEXREX_STATE_DIR"); d != "" {
		if !filepath.IsAbs(d) {
			return "", fmt.Errorf("HEXREX_STATE_DIR must be a full path, not %q", d)
		}
		return d, nil
	}
	if d := getenv("XDG_STATE_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "hexrex"), nil
	}
	if !filepath.IsAbs(home) {
		return "", errors.New("couldn't find your home folder")
	}
	return filepath.Join(home, ".local", "state", "hexrex"), nil
}

// Dir returns the state folder. It may not exist yet.
func (s *Store) Dir() string { return s.dir }

func (s *Store) file() string { return filepath.Join(s.dir, StateFile) }

// Damaged returns the path of a damaged file that was moved aside in this
// run, or "".
func (s *Store) Damaged() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.movedTo
}

// Favorites returns copies, newest first.
func (s *Store) Favorites() []theme.Theme {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clones(s.st.favorites)
}

// Recents returns copies, newest first.
func (s *Store) Recents() []theme.Theme {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clones(s.st.recents)
}

// LastTab returns "" if no tab was ever stored.
func (s *Store) LastTab() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.st.lastTab
}

// ToggleFavorite adds or removes a theme, matched by ID, and reports whether
// it's now a favorite.
func (s *Store) ToggleFavorite(t theme.Theme) (on bool, err error) {
	if err := storable(t); err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.st
	next.favorites = without(s.st.favorites, t.ID)
	on = len(next.favorites) == len(s.st.favorites)
	if on {
		next.favorites = slices.Insert(next.favorites, 0, clone(t))
	}
	if err := s.write(next); err != nil {
		return !on, err
	}
	return on, nil
}

// AddRecent puts a theme at the front of the recent list.
func (s *Store) AddRecent(t theme.Theme) error {
	if err := storable(t); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.st
	next.recents = slices.Insert(without(s.st.recents, t.ID), 0, clone(t))
	next.recents = next.recents[:min(len(next.recents), maxRecents)]
	return s.write(next)
}

// SetLastTab stores the tab to open next time.
func (s *Store) SetLastTab(tab string) error {
	tab = theme.CleanText(tab)
	s.mu.Lock()
	defer s.mu.Unlock()
	if tab == s.st.lastTab {
		return nil
	}
	next := s.st
	next.lastTab = tab
	return s.write(next)
}

// write saves the state to disk and only then keeps it. The caller holds mu.
func (s *Store) write(next state) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	if err := s.moveDamaged(); err != nil {
		return err
	}
	b, err := encode(next)
	if err != nil {
		return err
	}
	if err := WriteFileAtomic(s.file(), b); err != nil {
		return err
	}
	s.st = next
	return nil
}

func storable(t theme.Theme) error {
	if t.ID == "" || t.ID != theme.CleanText(t.ID) {
		return errors.New("this theme has no usable ID")
	}
	for n := range t.Extra {
		if n < 16 || n > 255 {
			return fmt.Errorf("this theme sets color %d, which isn't between 16 and 255", n)
		}
	}
	return nil
}

// without returns a new list that lacks one ID.
func without(themes []theme.Theme, id string) []theme.Theme {
	out := make([]theme.Theme, 0, len(themes)+1)
	for _, t := range themes {
		if t.ID != id {
			out = append(out, t)
		}
	}
	return out
}

func clone(t theme.Theme) theme.Theme {
	t.Extra = maps.Clone(t.Extra)
	return t
}

func clones(themes []theme.Theme) []theme.Theme {
	out := make([]theme.Theme, len(themes))
	for i, t := range themes {
		out[i] = clone(t)
	}
	return out
}

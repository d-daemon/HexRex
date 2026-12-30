// Package mine keeps the themes that the user made, and unfinished drafts.
package mine

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/d-daemon/hexrex/internal/builder"
	"github.com/d-daemon/hexrex/internal/store"
	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	fileVersion = 1
	maxFile     = 64 << 10
	maxEntries  = 2000
)

// An ID becomes a folder name, so nothing else is accepted.
var validID = regexp.MustCompile(`^mine-[0-9a-f]{16}$`)

// ErrExists means that an export would overwrite a file.
var ErrExists = errors.New("that file already exists")

// Entry is a theme the user made.
type Entry struct {
	ID, Name string
	Palette  builder.Palette
	AutoFill bool
	BasedOn  string // name of the starting theme, if any
	Updated  time.Time
	Draft    bool
}

// Theme is the entry as the rest of HexRex sees it.
func (e Entry) Theme() theme.Theme {
	t := e.Palette.Theme(e.Name)
	t.ID = e.ID
	return t
}

// NewID makes an ID that no other theme has.
func NewID() string {
	var b [8]byte
	rand.Read(b[:])
	return "mine-" + hex.EncodeToString(b[:])
}

type file struct {
	Version  int      `json:"version"`
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Updated  int64    `json:"updated"`
	AutoFill bool     `json:"auto_fill"`
	BasedOn  string   `json:"based_on,omitempty"`
	Seed     int      `json:"seed"`
	Colors   []string `json:"colors"` // in Slot order
	Locked   []int    `json:"locked"`
}

func encode(e Entry) ([]byte, error) {
	f := file{Version: fileVersion, ID: e.ID, Name: theme.CleanText(e.Name), Updated: e.Updated.Unix(), AutoFill: e.AutoFill,
		BasedOn: theme.CleanText(e.BasedOn), Seed: int(e.Palette.Seed), Locked: []int{}}
	if !validID.MatchString(e.ID) || f.Name == "" {
		return nil, fmt.Errorf("can't store a theme with ID %q and name %q", e.ID, f.Name)
	}
	for s, c := range e.Palette.Colors {
		f.Colors = append(f.Colors, c.Hex())
		if e.Palette.Locked[s] {
			f.Locked = append(f.Locked, s)
		}
	}
	b, err := json.MarshalIndent(f, "", "  ")
	return append(b, '\n'), err
}

var errDamaged = errors.New("damaged")

// decode trusts nothing in the file.
func decode(b []byte, id string) (Entry, error) {
	var f file
	if err := json.Unmarshal(b, &f); err != nil {
		return Entry{}, errDamaged
	}
	e := Entry{ID: f.ID, Name: theme.CleanText(f.Name), AutoFill: f.AutoFill, BasedOn: theme.CleanText(f.BasedOn), Updated: time.Unix(f.Updated, 0)}
	if f.Version != fileVersion || f.ID != id || !validID.MatchString(f.ID) || e.Name == "" || len(f.Colors) != int(builder.SlotCount) {
		return Entry{}, errDamaged
	}
	for s, text := range f.Colors {
		c, err := theme.ParseHex(text)
		if err != nil {
			return Entry{}, errDamaged
		}
		e.Palette.Colors[s] = c
	}
	for _, s := range f.Locked {
		if s < 0 || s >= int(builder.SlotCount) {
			return Entry{}, errDamaged
		}
		e.Palette.Locked[s] = true
	}
	seed := builder.Slot(f.Seed)
	if f.Seed < 0 || seed > builder.Cyan || seed != 0 && !e.Palette.Locked[seed] {
		return Entry{}, errDamaged
	}
	e.Palette.Seed = seed
	return e, nil
}

// Library is safe to use from several goroutines.
type Library struct {
	dir     string
	mu      sync.Mutex
	saved   map[string]Entry
	drafts  map[string]Entry
	damaged []string
}

// Open reads the themes in the state folder. It moves damaged files aside and
// goes on.
func Open(stateDir string) (*Library, error) {
	l := &Library{dir: filepath.Join(stateDir, "mine")}
	var err, draftErr error
	l.saved, err = l.read(l.dir, false)
	l.drafts, draftErr = l.read(l.draftDir(), true)
	return l, errors.Join(err, draftErr)
}

func (l *Library) draftDir() string { return filepath.Join(l.dir, "drafts") }

func (l *Library) read(dir string, draft bool) (map[string]Entry, error) {
	out := map[string]Entry{}
	files, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	var problems error
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok || !validID.MatchString(id) || !f.Type().IsRegular() || len(out) == maxEntries {
			continue
		}
		path := filepath.Join(dir, f.Name())
		b, err := readFile(path)
		if err != nil {
			problems = errors.Join(problems, err)
			continue
		}
		e, err := decode(b, id)
		if err != nil {
			aside := path + ".damaged"
			if err := os.Rename(path, aside); err != nil {
				problems = errors.Join(problems, err)
			} else {
				l.damaged = append(l.damaged, aside)
			}
			continue
		}
		e.Draft = draft
		out[id] = e
	}
	return out, problems
}

func readFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if len(b) > maxFile {
		return nil, nil // too large to be one of ours, so it counts as damaged
	}
	return b, err
}

// Damaged lists the files that Open moved aside.
func (l *Library) Damaged() []string { return l.damaged }

// List returns every theme, the newest first. A draft replaces its saved
// version.
func (l *Library) List() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Entry
	for id, e := range l.saved {
		if _, ok := l.drafts[id]; !ok {
			out = append(out, e)
		}
	}
	for _, e := range l.drafts {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b Entry) int { return cmp.Or(b.Updated.Compare(a.Updated), cmp.Compare(a.ID, b.ID)) })
	return out
}

// Get returns the draft if there is one, or else the saved theme.
func (l *Library) Get(id string) (Entry, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e, ok := l.drafts[id]; ok {
		return e, true
	}
	e, ok := l.saved[id]
	return e, ok
}

// Saved returns the saved theme, even if there's a newer draft.
func (l *Library) Saved(id string) (Entry, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.saved[id]
	return e, ok
}

func (l *Library) write(e Entry, dir string) error {
	b, err := encode(e)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return store.WriteFileAtomic(filepath.Join(dir, e.ID+".json"), b)
}

func remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Save stores a finished theme and removes its draft.
func (l *Library) Save(e Entry) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	e.Name, e.Draft = theme.CleanText(e.Name), false
	if err := l.write(e, l.dir); err != nil {
		return err
	}
	l.saved[e.ID] = e
	return l.deleteDraft(e.ID)
}

// SaveDraft stores unfinished work next to the saved theme, if there is one.
func (l *Library) SaveDraft(e Entry) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	e.Name, e.Draft = theme.CleanText(e.Name), true
	if err := l.write(e, l.draftDir()); err != nil {
		return err
	}
	l.drafts[e.ID] = e
	return nil
}

func (l *Library) deleteDraft(id string) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("%.60q isn't one of your themes", id)
	}
	if err := remove(filepath.Join(l.draftDir(), id+".json")); err != nil {
		return err
	}
	delete(l.drafts, id)
	return nil
}

// DeleteDraft removes only the draft.
func (l *Library) DeleteDraft(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.deleteDraft(id)
}

// Rename changes the name of a theme and its draft. Two themes may share one.
func (l *Library) Rename(id, name string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if name = theme.CleanText(name); name == "" {
		return errors.New("a theme needs a name")
	}
	found := false
	for _, place := range []struct {
		entries map[string]Entry
		dir     string
	}{{l.saved, l.dir}, {l.drafts, l.draftDir()}} {
		if e, ok := place.entries[id]; ok {
			found = true
			e.Name = name
			if err := l.write(e, place.dir); err != nil {
				return err
			}
			place.entries[id] = e
		}
	}
	if !found {
		return fmt.Errorf("%.60q isn't one of your themes", id)
	}
	return nil
}

// Delete removes a theme and its draft.
func (l *Library) Delete(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.deleteDraft(id); err != nil {
		return err
	}
	if err := remove(filepath.Join(l.dir, id+".json")); err != nil {
		return err
	}
	delete(l.saved, id)
	return nil
}

// Export writes a Ghostty theme file. The folder has to exist. A file that it
// overwrites keeps its permissions.
func Export(e Entry, path string, overwrite bool) error {
	var b bytes.Buffer
	if err := e.Theme().WriteGhostty(&b); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	switch {
	case err == nil && !info.Mode().IsRegular():
		return errors.New("that isn't a normal file")
	case err == nil && !overwrite:
		return ErrExists
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return err
	}
	if !overwrite {
		// Another program could create it right now. This never overwrites.
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, fs.ErrExist) {
			return ErrExists
		}
		if err != nil {
			return err
		}
		_, err = f.Write(b.Bytes())
		return errors.Join(err, f.Close())
	}
	mode := fs.FileMode(0o644)
	if info != nil {
		mode = info.Mode().Perm()
	}
	if err := store.WriteFileAtomic(path, b.Bytes()); err != nil {
		return err
	}
	return os.Chmod(path, mode) // the atomic write makes it private
}

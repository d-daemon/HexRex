package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	formatVersion = 1
	maxStateSize  = 16 << 20
)

// These types are the file format. They're separate from theme.Theme so that
// a change there can't silently change the format.
type fileState struct {
	Version   int               `json:"version"`
	LastTab   string            `json:"last_tab"`
	Favorites []json.RawMessage `json:"favorites"`
	Recents   []json.RawMessage `json:"recents"`
}

type fileTheme struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Light       bool              `json:"light"`
	Background  string            `json:"background"`
	Foreground  string            `json:"foreground"`
	Cursor      string            `json:"cursor"`
	CursorText  string            `json:"cursor_text"`
	SelectionBG string            `json:"selection_bg"`
	SelectionFG string            `json:"selection_fg"`
	ANSI        []string          `json:"ansi"`
	Extra       map[string]string `json:"extra,omitempty"`
	License     string            `json:"license"`
	Author      string            `json:"author"`
	SourceURL   string            `json:"source_url"`
	PairID      string            `json:"pair_id"`
	Rank        int               `json:"rank"`
	Origin      string            `json:"origin"`
}

func encode(s state) ([]byte, error) {
	f := fileState{Version: formatVersion, LastTab: s.lastTab}
	var err error
	if f.Favorites, err = encodeThemes(s.favorites); err != nil {
		return nil, err
	}
	if f.Recents, err = encodeThemes(s.recents); err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(f, "", "  ")
	return append(b, '\n'), err
}

func encodeThemes(themes []theme.Theme) ([]json.RawMessage, error) {
	out := make([]json.RawMessage, 0, len(themes))
	for _, t := range themes {
		f := fileTheme{
			ID: t.ID, Name: t.Name, Light: t.Light,
			Background: t.Background.Hex(), Foreground: t.Foreground.Hex(), Cursor: t.Cursor.Hex(), CursorText: t.CursorText.Hex(),
			SelectionBG: t.SelectionBG.Hex(), SelectionFG: t.SelectionFG.Hex(),
			License: t.License, Author: t.Author, SourceURL: t.SourceURL, PairID: t.PairID, Rank: t.Rank, Origin: t.Origin,
		}
		for _, c := range t.ANSI {
			f.ANSI = append(f.ANSI, c.Hex())
		}
		for n, c := range t.Extra {
			if f.Extra == nil {
				f.Extra = map[string]string{}
			}
			f.Extra[strconv.Itoa(n)] = c.Hex()
		}
		b, err := json.Marshal(f)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

func (f fileTheme) theme() (theme.Theme, error) {
	t := theme.Theme{
		ID: f.ID, Name: theme.CleanText(f.Name), Light: f.Light, License: theme.CleanText(f.License), Author: theme.CleanText(f.Author),
		SourceURL: cleanLink(f.SourceURL), PairID: theme.CleanText(f.PairID), Rank: f.Rank, Origin: theme.CleanText(f.Origin),
	}
	if len(f.ANSI) != len(t.ANSI) {
		return t, fmt.Errorf("%d colors instead of 16", len(f.ANSI))
	}
	var err error
	set := func(to *theme.RGB, hex string) {
		c, e := theme.ParseHex(hex)
		*to, err = c, errors.Join(err, e)
	}
	set(&t.Background, f.Background)
	set(&t.Foreground, f.Foreground)
	set(&t.Cursor, f.Cursor)
	set(&t.CursorText, f.CursorText)
	set(&t.SelectionBG, f.SelectionBG)
	set(&t.SelectionFG, f.SelectionFG)
	for i := range t.ANSI {
		set(&t.ANSI[i], f.ANSI[i])
	}
	for k, hex := range f.Extra {
		n, e := strconv.Atoi(k)
		if e != nil {
			return t, e
		}
		var c theme.RGB
		set(&c, hex)
		if t.Extra == nil {
			t.Extra = map[int]theme.RGB{}
		}
		t.Extra[n] = c
	}
	return t, errors.Join(err, storable(t))
}

// cleanLink removes control and invisible characters, but never shortens.
func cleanLink(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
}

// ErrNewer means that a later HexRex wrote a file. It isn't damaged, so leave
// it as it is for that version.
var ErrNewer = errors.New("made by a newer HexRex")

// IsNewer reads only the version, because the rest may have changed.
func IsNewer(b []byte, known int) bool {
	var f struct {
		Version int `json:"version"`
	}
	return json.Unmarshal(b, &f) == nil && f.Version > known
}

// load reads state.json. If the file is damaged, it returns what could be
// saved from it. An error means the file couldn't be read at all, which says
// nothing about its content.
func load(path string) (s state, damaged bool, err error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return state{}, false, nil
	}
	if err != nil {
		return state{}, false, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxStateSize+1))
	if err != nil {
		return state{}, false, err
	}
	var in fileState
	if len(b) <= maxStateSize && IsNewer(b, formatVersion) {
		return state{}, false, ErrNewer
	}
	if len(b) > maxStateSize || json.Unmarshal(b, &in) != nil || in.Version != formatVersion {
		return state{}, true, nil
	}
	s.lastTab = theme.CleanText(in.LastTab)
	var bad1, bad2 bool
	s.favorites, bad1 = decodeThemes(in.Favorites)
	s.recents, bad2 = decodeThemes(in.Recents)
	s.recents = s.recents[:min(len(s.recents), maxRecents)]
	return s, bad1 || bad2, nil
}

func decodeThemes(in []json.RawMessage) (out []theme.Theme, bad bool) {
	seen := map[string]bool{}
	for _, raw := range in {
		var f fileTheme
		if json.Unmarshal(raw, &f) != nil {
			bad = true
			continue
		}
		t, err := f.theme()
		if err != nil {
			bad = true
			continue
		}
		if !seen[t.ID] {
			seen[t.ID] = true
			out = append(out, t)
		}
	}
	return out, bad
}

// Tests replace these.
var (
	now      = time.Now
	moveFile = renameNew
)

// renameNew renames a file, and fails if the new name is taken.
func renameNew(from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return fs.ErrExist
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(from, to)
}

// The caller holds mu.
func (s *Store) moveDamaged() error {
	if !s.broken {
		return nil
	}
	base := s.file() + ".damaged-" + now().Format("20060102-150405")
	to := base
	for i := 2; ; i++ {
		err := moveFile(s.file(), to)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) || i > 1000 {
			return fmt.Errorf("moving the damaged %s: %w", s.file(), err)
		}
		to = base + "-" + strconv.Itoa(i)
	}
	s.broken, s.movedTo = false, to
	return nil
}

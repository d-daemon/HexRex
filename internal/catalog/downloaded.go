package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/d-daemon/hexrex/internal/store"
	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	storedVersion = 1
	maxStored     = 16 << 20
)

// Tests replace this.
var writeFile = store.WriteFileAtomic

type stored struct {
	Version int           `json:"version"`
	SHA256  string        `json:"sha256"` // of the archive the themes came from
	Themes  []storedTheme `json:"themes"`

	themes []theme.Theme
}

type storedTheme struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	License   string `json:"license"`
	Author    string `json:"author"`
	SourceURL string `json:"source_url"`
	PairID    string `json:"pair_id"`
	Ghostty   string `json:"ghostty"` // the colors, as a Ghostty theme file
}

func (d *Downloader) file() string { return filepath.Join(d.dir, "themes.json") }

// save replaces the stored themes in one step. The caller holds mu.
func (d *Downloader) save(s stored) error {
	s.Version, s.Themes = storedVersion, []storedTheme{}
	for _, t := range s.themes {
		var b bytes.Buffer
		if err := t.WriteGhostty(&b); err != nil {
			return err
		}
		s.Themes = append(s.Themes, storedTheme{t.ID, t.Name, t.License, t.Author, t.SourceURL, t.PairID, b.String()})
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d.dir, 0o700); err != nil {
		return err
	}
	return writeFile(d.file(), b)
}

// Load reads the stored themes. Without a download it returns none. current is
// false if Fetch would change something: they came from another archive, or
// some were deleted.
func (d *Downloader) Load() (themes []theme.Theme, current bool, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, err := d.read()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	return s.themes, err == nil && s.SHA256 == d.source.ArchiveSHA256 && len(s.themes) == len(d.index), err
}

var errDamaged = errors.New("damaged")

func (d *Downloader) read() (stored, error) {
	f, err := os.Open(d.file())
	if err != nil {
		return stored{}, err
	}
	b, err := io.ReadAll(io.LimitReader(f, maxStored+1))
	f.Close()
	if err != nil {
		return stored{}, err
	}
	s, err := d.parse(b)
	if err == nil {
		return s, nil
	}
	aside := d.file() + ".damaged"
	if err := os.Rename(d.file(), aside); err != nil {
		return stored{}, fmt.Errorf("the downloaded themes are damaged: %w", err)
	}
	return stored{}, fmt.Errorf("the downloaded themes were %w. The old file is %s", errDamaged, aside)
}

func (d *Downloader) parse(b []byte) (stored, error) {
	var s stored
	if len(b) > maxStored {
		return s, errDamaged
	}
	if err := json.Unmarshal(b, &s); err != nil || s.Version != storedVersion {
		return s, errDamaged
	}
	seen := map[string]bool{}
	for _, x := range s.Themes {
		// Anyone could have edited the file, so clean everything again.
		o := Other{ID: x.ID, Name: theme.CleanText(x.Name), License: theme.CleanText(x.License), Author: theme.CleanText(x.Author), PairID: x.PairID}
		if strings.HasPrefix(x.SourceURL, "https://") || strings.HasPrefix(x.SourceURL, "http://") {
			o.SourceURL = theme.CleanText(x.SourceURL)
		}
		if o.License == "" {
			o.License = "unknown"
		}
		if !ValidID(o.PairID) {
			o.PairID = ""
		}
		t, err := theme.ParseGhostty(o.Name, strings.NewReader(x.Ghostty))
		if err != nil || !ValidID(o.ID) || o.Name == "" || seen[o.ID] {
			return s, errDamaged
		}
		seen[o.ID] = true
		// A newer HexRex may have it built in, or know that it's nonfree.
		if !d.builtin[o.ID] && !d.nonfree(o.Name) {
			s.themes = append(s.themes, labeled(t, o))
		}
	}
	return s, nil
}

// Remove deletes one downloaded theme. Favorites have their own copy.
func (d *Downloader) Remove(id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, err := d.read()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(s.themes, func(t theme.Theme) bool { return t.ID == id })
	if i < 0 {
		return fmt.Errorf("%.70q isn't a downloaded theme", id)
	}
	s.themes = slices.Delete(s.themes, i, i+1)
	return d.save(s)
}

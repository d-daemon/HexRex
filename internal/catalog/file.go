package catalog

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode"

	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	fileVersion = 1
	maxFileSize = 32 << 20 // unpacked
	maxIDLength = 64
)

// File is the content of catalog.json.gz. tools/catalog writes it.
type File struct {
	Version int           `json:"version"`
	Source  Source        `json:"source"`
	Themes  []theme.Theme `json:"themes"`  // built in, sorted by ID
	Others  []Other       `json:"others"`  // allowed as downloads only
	Nonfree []string      `json:"nonfree"` // names that must never be offered
}

// Source says which upstream archive the catalog was built from.
type Source struct {
	Release       string `json:"release"`
	ArchiveURL    string `json:"archive_url"`
	ArchiveSHA256 string `json:"archive_sha256"`
	ArchiveSize   int64  `json:"archive_size"`
}

// Other is a theme that isn't built in. It has no colors here.
type Other struct {
	File      string `json:"file"` // name inside the archive
	ID        string `json:"id"`
	Name      string `json:"name"`
	PairID    string `json:"pair_id,omitempty"`
	License   string `json:"license"`
	Author    string `json:"author,omitempty"`
	SourceURL string `json:"source_url,omitempty"`
}

// Encode compresses a file. The gzip header has no time in it.
func Encode(f File) ([]byte, error) {
	var b bytes.Buffer
	z, err := gzip.NewWriterLevel(&b, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if err := json.NewEncoder(z).Encode(f); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Decode reads what Encode writes, and checks the version and every ID.
func Decode(b []byte) (File, error) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return File{}, fmt.Errorf("reading the catalog: %w", err)
	}
	data, err := io.ReadAll(io.LimitReader(z, maxFileSize+1))
	if err != nil {
		return File{}, fmt.Errorf("reading the catalog: %w", err)
	}
	if len(data) > maxFileSize {
		return File{}, errors.New("the catalog is too large")
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return File{}, fmt.Errorf("reading the catalog: %w", err)
	}
	if f.Version != fileVersion {
		return File{}, fmt.Errorf("catalog version %d isn't supported", f.Version)
	}
	seen := map[string]bool{}
	check := func(id string) error {
		if !ValidID(id) || seen[id] {
			return fmt.Errorf("the catalog has a bad or repeated ID: %.70q", id)
		}
		seen[id] = true
		return nil
	}
	for _, t := range f.Themes {
		if err := check(t.ID); err != nil {
			return File{}, err
		}
	}
	for _, o := range f.Others {
		if err := check(o.ID); err != nil {
			return File{}, err
		}
	}
	return f, nil
}

var embeddable = map[string]bool{
	"MIT": true, "Apache-2.0": true, "ISC": true, "BSD-2-Clause": true, "BSD-3-Clause": true, "CC0-1.0": true,
	"CC-BY-4.0": true, "WTFPL": true, "Unlicense": true, "MIT OR Apache-2.0": true,
}

// Embeddable reports whether a theme with this exact license may be built in.
func Embeddable(license string) bool { return embeddable[license] }

var idPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ValidID reports whether an ID is safe to use as a folder name.
func ValidID(id string) bool { return len(id) <= maxIDLength && idPattern.MatchString(id) }

// MakeID suggests an ID for a theme name. The caller handles collisions.
func MakeID(name string) string {
	var b strings.Builder
	for _, r := range fold(strings.ReplaceAll(name, "+", " plus ")) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	id := strings.Join(strings.Fields(b.String()), "-")
	if len(id) > maxIDLength-4 { // room for a number
		id = strings.TrimRight(id[:maxIDLength-4], "-")
	}
	if id == "" {
		return "theme"
	}
	return id
}

var accents = func() map[rune]string {
	m := map[rune]string{'ß': "ss", 'æ': "ae", 'œ': "oe", 'þ': "th"}
	for plain, letters := range map[string]string{
		"a": "àáâãäåāăą", "c": "çćĉċč", "d": "ďđð", "e": "èéêëēĕėęě", "g": "ĝğġģ", "h": "ĥħ", "i": "ìíîïĩīĭįı", "j": "ĵ", "k": "ķ",
		"l": "ĺļľŀł", "n": "ñńņňŉ", "o": "òóôõöøōŏő", "r": "ŕŗř", "s": "śŝşšș", "t": "ţťŧț", "u": "ùúûüũūŭůűų", "w": "ŵ", "y": "ýÿŷ", "z": "źżž",
	} {
		for _, r := range letters {
			m[r] = plain
		}
	}
	return m
}()

// fold lowercases text and drops common Latin accents.
func fold(s string) string {
	var b strings.Builder
	for _, r := range s {
		r = unicode.ToLower(r)
		if plain, ok := accents[r]; ok {
			b.WriteString(plain)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

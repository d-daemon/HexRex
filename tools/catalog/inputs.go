package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/d-daemon/hexrex/internal/catalog"
)

const (
	maxArchiveFiles = 5000
	maxThemeSize    = 64 << 10
	maxArchiveSize  = 16 << 20
	maxLinkLength   = 500
)

type upstream struct {
	Version        int    `json:"version"`
	Release        string `json:"release"`
	ArchiveURL     string `json:"archive_url"`
	ArchiveSHA256  string `json:"archive_sha256"`
	ArchiveSize    int64  `json:"archive_size"`
	LicensesURL    string `json:"licenses_url"`
	LicensesSHA256 string `json:"licenses_sha256"`
	CreditsURL     string `json:"credits_url"`
	CreditsSHA256  string `json:"credits_sha256"`
}

type pinned struct{ name, url, sha256 string }

func (u upstream) files() []pinned {
	return []pinned{
		{archiveName, u.ArchiveURL, u.ArchiveSHA256},
		{licensesName, u.LicensesURL, u.LicensesSHA256},
		{creditsName, u.CreditsURL, u.CreditsSHA256},
	}
}

func (u upstream) source() catalog.Source {
	return catalog.Source{Release: u.Release, ArchiveURL: u.ArchiveURL, ArchiveSHA256: u.ArchiveSHA256, ArchiveSize: u.ArchiveSize}
}

type override struct {
	Theme          string `json:"theme"`
	License        string `json:"license"`
	Author         string `json:"author"`
	Source         string `json:"source"`
	Checked        string `json:"checked"`
	ColorsCompared bool   `json:"colors_compared"`
	Note           string `json:"note,omitempty"` // any colors that differ
}

type overrideFile struct {
	Version   int        `json:"version"`
	Overrides []override `json:"overrides"`
}

// authorEntry credits a theme whose author can't be read from upstream's
// files. Source is where the credit was found.
type authorEntry struct {
	Author string `json:"author"`
	Source string `json:"source"`
}

type authorFile struct {
	Version int                    `json:"version"`
	Authors map[string]authorEntry `json:"authors"`
}

type popularEntry struct {
	ID   string `json:"id"`
	Pair string `json:"pair,omitempty"`
}

type popularFile struct {
	Version int            `json:"version"`
	Themes  []popularEntry `json:"themes"`
}

// readJSON reads a hand-edited file and refuses anything unexpected in it.
func readJSON(file string, v any) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("%s: extra text at the end", file)
	}
	var head struct{ Version int }
	if err := json.Unmarshal(b, &head); err != nil || head.Version != 1 {
		return fmt.Errorf("%s: version must be 1", file)
	}
	return nil
}

func checksum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func readPinned(ps paths, u upstream) (map[string][]byte, error) {
	out := map[string][]byte{}
	for _, f := range u.files() {
		b, err := os.ReadFile(ps.cached(f.name))
		if err != nil {
			return nil, fmt.Errorf("%w (run the fetch command first)", err)
		}
		if checksum(b) != f.sha256 {
			return nil, fmt.Errorf("%s doesn't match its pinned checksum", f.name)
		}
		out[f.name] = b
	}
	if int64(len(out[archiveName])) != u.ArchiveSize {
		return nil, fmt.Errorf("%s doesn't have its pinned size", archiveName)
	}
	return out, nil
}

// get downloads one file over HTTPS.
func get(transport http.RoundTripper, url string) ([]byte, error) {
	client := &http.Client{Transport: transport, Timeout: time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 5 {
			return errors.New("refused a redirect")
		}
		return nil
	}}
	res, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxArchiveSize+1))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK || len(b) > maxArchiveSize {
		return nil, fmt.Errorf("status %d, %d bytes", res.StatusCode, len(b))
	}
	return b, nil
}

func fetch(ps paths, out io.Writer) error {
	var u upstream
	if err := readJSON(ps.upstream, &u); err != nil {
		return err
	}
	for _, f := range u.files() {
		if goodLink(f.url) == "" {
			return fmt.Errorf("bad address for %s", f.name)
		}
		b, err := get(http.DefaultTransport, f.url)
		if err != nil {
			return fmt.Errorf("%s: %w", f.name, err)
		}
		if checksum(b) != f.sha256 {
			return fmt.Errorf("%s doesn't match its pinned checksum", f.name)
		}
		if err := writeAll(map[string][]byte{ps.cached(f.name): b}); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s: %d bytes, checksum matches\n", f.name, len(b))
	}
	return nil
}

// readArchive returns the theme files by name, without unpacking to disk.
func readArchive(b []byte) (map[string][]byte, error) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("the archive: %w", err)
	}
	r, out, total := tar.NewReader(z), map[string][]byte{}, 0
	for {
		h, err := r.Next()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("the archive: %w", err)
		}
		if h.Typeflag == tar.TypeDir && strings.TrimSuffix(h.Name, "/") == "ghostty" {
			continue
		}
		name, ok := strings.CutPrefix(h.Name, "ghostty/")
		if !ok || name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
			return nil, fmt.Errorf("the archive has an unexpected path %q", h.Name)
		}
		if h.Typeflag != tar.TypeReg {
			return nil, fmt.Errorf("%q in the archive isn't a regular file", name)
		}
		if _, dup := out[name]; dup {
			return nil, fmt.Errorf("%q is in the archive twice", name)
		}
		if len(out) == maxArchiveFiles {
			return nil, errors.New("the archive has too many files")
		}
		data, err := io.ReadAll(io.LimitReader(r, maxThemeSize+1))
		if err != nil {
			return nil, fmt.Errorf("the archive: %w", err)
		}
		total += len(data)
		if len(data) > maxThemeSize || total > maxArchiveSize {
			return nil, fmt.Errorf("%q in the archive is too large", name)
		}
		out[name] = data
	}
}

type licenseEntry struct {
	License string `yaml:"license"`
	Source  string `yaml:"source"`
	Note    string `yaml:"note"`
}

func readLicenses(b []byte) (map[string]licenseEntry, error) {
	out := map[string]licenseEntry{}
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if err := d.Decode(&out); err != nil {
		return nil, fmt.Errorf("%s: %w", licensesName, err)
	}
	return out, nil
}

// goodLink returns the link if it's safe to show and open, or "".
func goodLink(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(s) > maxLinkLength ||
		strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) || r == ' ' }) {
		return ""
	}
	return s
}

// sourceLink returns the first link of a license entry. A few entries list
// several links; all of them must be good.
func sourceLink(s string) string {
	first := ""
	for i, f := range strings.Fields(s) {
		l := goodLink(f)
		if l == "" {
			return ""
		}
		if i == 0 {
			first = l
		}
	}
	return first
}

// credits holds the sentences of upstream's CREDITS.md that name an author.
type credits []credit

type credit struct{ themes, author string }

var (
	blankLines = regexp.MustCompile(`\n\s*\n`)
	madeBy     = regexp.MustCompile(`(?i)\b(?:created|made|designed|submitted|contributed|authored|written|ported|adapted|provided|developed|added|generated|built|crafted)\b[^.\[]{0,60}?\bby\b`)
	linkedName = regexp.MustCompile(`^\[([^\]]+)\]\(`)
	afterName  = regexp.MustCompile(`[,;:(]|\.(?:\s|$)|\s(?:in|as|for|from|via|with|based|and|on|—|–|-)\s`)
)

func parseCredits(text string) credits {
	var out credits
	for _, p := range blankLines.Split(text, -1) {
		p = strings.Join(strings.Fields(p), " ")
		m := madeBy.FindStringIndex(p)
		if m == nil {
			continue
		}
		themes, rest := p[:m[0]], strings.TrimSpace(p[m[1]:])
		if i := strings.LastIndex(themes, ". The "); i >= 0 {
			themes = themes[i+2:]
		}
		author := ""
		if a := linkedName.FindStringSubmatch(rest); a != nil {
			author = a[1]
		} else {
			if i := afterName.FindStringIndex(rest); i != nil {
				rest = rest[:i[0]]
			}
			if n := len(strings.Fields(rest)); n >= 1 && n <= 5 {
				author = rest
			}
		}
		if author != "" {
			out = append(out, credit{themes, author})
		}
	}
	return out
}

// author returns the one author credited for a theme, or "" if there is
// none, or more than one.
func (c credits) author(theme string) string {
	found := ""
	for _, e := range c {
		if !lists(e.themes, theme) {
			continue
		}
		if found != "" && found != e.author {
			return ""
		}
		found = e.author
	}
	return found
}

// lists reports whether a sentence such as "The A, B, and C themes were"
// names exactly this theme.
func lists(sentence, theme string) bool {
	for from := 0; ; {
		i := strings.Index(sentence[from:], theme)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(theme)
		if hasAnySuffix(sentence[:start], "The ", "the ", ", ", "and ", "themes ", "theme ", ": ") || start == 0 {
			after := sentence[end:]
			if after == "" || hasAnyPrefix(after, ",", " theme", " and ", " color", " scheme", " was", " were", " is ", " are ", " (dark", " (light") {
				return true
			}
		}
		from = start + 1
	}
}

func hasAnySuffix(s string, options ...string) bool {
	for _, o := range options {
		if strings.HasSuffix(s, o) {
			return true
		}
	}
	return false
}

func hasAnyPrefix(s string, options ...string) bool {
	for _, o := range options {
		if strings.HasPrefix(s, o) {
			return true
		}
	}
	return false
}

var projectLink = regexp.MustCompile(`^https://(?:github|gitlab)\.com/([\w.-]+/[\w.-]+)`)

// projectOf returns the owner/name of the project a link points to. A link to
// the collection itself says nothing about the author.
func projectOf(link string) string {
	m := projectLink.FindStringSubmatch(link)
	if m == nil || strings.EqualFold(m[1], "mbadolato/iTerm2-Color-Schemes") {
		return ""
	}
	return strings.TrimSuffix(m[1], ".git")
}

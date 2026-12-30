package catalog

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"unicode"

	"github.com/d-daemon/hexrex/internal/theme"
)

const archiveFolder = "ghostty/"

type limits struct {
	entries int
	file    int64
	total   int64 // of the unpacked stream, with headers and skipped files
}

// Well above the real collection, which has 1,329 files and 631 KB.
var defaultLimits = limits{entries: 5000, file: 64 << 10, total: 8 << 20}

var errTooLarge = errors.New("the archive is too large")

// capped fails, instead of ending quietly, once too much was read.
type capped struct {
	r    io.Reader
	left int64
}

func (c *capped) Read(p []byte) (int, error) {
	if c.left <= 0 {
		return 0, errTooLarge
	}
	n, err := c.r.Read(p[:min(int64(len(p)), c.left)])
	c.left -= int64(n)
	return n, err
}

// unpack reads the archive in memory and returns the themes on the index.
// One suspicious entry refuses the whole archive, because an archive like
// that isn't one to trust.
func (d *Downloader) unpack(archive []byte) ([]theme.Theme, error) {
	z, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	stream := &capped{z, d.limits.total}
	r := tar.NewReader(stream)
	seen := map[string]bool{}
	var out []theme.Theme
	for n := 0; ; n++ {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if n >= d.limits.entries {
			return nil, errors.New("the archive has too many files")
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		name := strings.TrimSuffix(h.Name, "/")
		if !safePath(name) {
			return nil, fmt.Errorf("the archive has an unsafe path: %.80q", h.Name)
		}
		if h.Typeflag == tar.TypeDir {
			continue
		}
		if h.Typeflag != tar.TypeReg {
			return nil, fmt.Errorf("the archive has a link or special file: %.80q", h.Name)
		}
		if seen[name] {
			return nil, fmt.Errorf("the archive has %.80q twice", h.Name)
		}
		seen[name] = true
		data, err := io.ReadAll(io.LimitReader(r, d.limits.file+1))
		if err != nil {
			return nil, err
		}
		if int64(len(data)) > d.limits.file {
			return nil, fmt.Errorf("a file in the archive is too large: %.80q", h.Name)
		}
		file, ok := strings.CutPrefix(name, archiveFolder)
		o, listed := d.index[file]
		if !ok || !listed || d.nonfree(file) || d.nonfree(o.Name) {
			continue
		}
		t, err := theme.ParseGhostty(o.Name, bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%.80q: %w", h.Name, err)
		}
		out = append(out, labeled(t, o))
	}
	// Read on to the end, so that a cut-off archive is noticed.
	if _, err := io.Copy(io.Discard, stream); err != nil {
		return nil, err
	}
	if len(out) != len(d.index) {
		return nil, fmt.Errorf("the archive has %d of the %d themes", len(out), len(d.index))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func safePath(name string) bool {
	return name != "" && name != "." && !strings.HasPrefix(name, "/") && path.Clean(name) == name && name != ".." && !strings.HasPrefix(name, "../") &&
		!strings.ContainsFunc(name, func(r rune) bool { return r == '\\' || unicode.IsControl(r) || r == unicode.ReplacementChar })
}

// labeled adds what the index knows about a theme.
func labeled(t theme.Theme, o Other) theme.Theme {
	t.ID, t.Name, t.License, t.Author, t.SourceURL, t.PairID = o.ID, o.Name, o.License, o.Author, o.SourceURL, o.PairID
	t.Origin = theme.Downloaded
	return t
}

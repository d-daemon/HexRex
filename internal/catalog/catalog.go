// Package catalog holds the themes built into HexRex, and searches them.
package catalog

import (
	_ "embed"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/d-daemon/hexrex/internal/theme"
)

//go:embed catalog.json.gz
var embedded []byte

const (
	originBuiltin    = "builtin"
	originDownloaded = "downloaded"
)

// Catalog is a set of themes. Its methods return copies.
type Catalog struct {
	source  Source
	others  []Other
	nonfree map[string]bool
	themes  []theme.Theme // sorted for All
}

// Load returns a new catalog of the built-in themes.
func Load() (*Catalog, error) {
	f, err := Decode(embedded)
	if err != nil {
		return nil, err
	}
	return New(f), nil
}

// New returns a catalog with the content of a file.
func New(f File) *Catalog {
	c := &Catalog{source: f.Source, others: f.Others, nonfree: map[string]bool{}, themes: slices.Clone(f.Themes)}
	for _, n := range f.Nonfree {
		c.nonfree[plainName(n)] = true
	}
	for i := range c.themes {
		c.themes[i].Origin = originBuiltin
	}
	c.sort()
	return c
}

func (c *Catalog) sort() {
	sort.Slice(c.themes, func(i, j int) bool { return nameLess(c.themes[i], c.themes[j]) })
}

func nameLess(a, b theme.Theme) bool {
	if x, y := strings.ToLower(a.Name), strings.ToLower(b.Name); x != y {
		return x < y
	}
	return a.ID < b.ID
}

func clone(t theme.Theme) theme.Theme {
	t.Extra = maps.Clone(t.Extra)
	return t
}

// All returns every theme, sorted by name.
func (c *Catalog) All() []theme.Theme { return c.filter(func(theme.Theme) bool { return true }) }

func (c *Catalog) filter(keep func(theme.Theme) bool) []theme.Theme {
	out := make([]theme.Theme, 0, len(c.themes))
	for _, t := range c.themes {
		if keep(t) {
			out = append(out, clone(t))
		}
	}
	return out
}

// ByID finds one theme.
func (c *Catalog) ByID(id string) (theme.Theme, bool) {
	if i := c.index(id); i >= 0 {
		return clone(c.themes[i]), true
	}
	return theme.Theme{}, false
}

func (c *Catalog) index(id string) int {
	for i := range c.themes {
		if c.themes[i].ID == id {
			return i
		}
	}
	return -1
}

// Popular returns the hand-picked themes in rank order.
func (c *Catalog) Popular() []theme.Theme {
	out := c.filter(func(t theme.Theme) bool { return t.Rank > 0 })
	sort.SliceStable(out, func(i, j int) bool { return out[i].Rank < out[j].Rank })
	return out
}

// Pair returns the matching light or dark theme, if there is one.
func (c *Catalog) Pair(id string) (theme.Theme, bool) {
	t, ok := c.ByID(id)
	if !ok || t.PairID == "" {
		return theme.Theme{}, false
	}
	p, ok := c.ByID(t.PairID)
	if !ok || p.Light == t.Light {
		return theme.Theme{}, false
	}
	return p, true
}

// Add brings in downloaded themes and ignores all others. A theme with no ID
// is looked up by name in the list of allowed downloads. Nonfree themes and
// themes that would replace a built-in one are skipped. A newer copy of an
// added theme replaces the older one.
//
// Add must not run at the same time as any other method.
func (c *Catalog) Add(themes []theme.Theme) {
	for _, t := range themes {
		if t.Origin != originDownloaded || c.IsNonfree(t.Name) {
			continue
		}
		if t.ID == "" {
			o, ok := c.other(t.Name)
			if !ok {
				continue
			}
			t.ID, t.License, t.Author, t.SourceURL, t.PairID = o.ID, o.License, o.Author, o.SourceURL, o.PairID
		}
		if !ValidID(t.ID) {
			continue
		}
		t = clone(t)
		if i := c.index(t.ID); i < 0 {
			c.themes = append(c.themes, t)
		} else if c.themes[i].Origin != originBuiltin {
			c.themes[i] = t
		}
	}
	c.sort()
}

// Drop takes out a downloaded theme. Like Add, it must not run at the same
// time as any other method.
func (c *Catalog) Drop(id string) {
	if i := c.index(id); i >= 0 && c.themes[i].Origin == originDownloaded {
		c.themes = slices.Delete(c.themes, i, i+1)
	}
}

func (c *Catalog) other(name string) (Other, bool) {
	for _, o := range c.others {
		if o.Name == name {
			return o, true
		}
	}
	return Other{}, false
}

// IsNonfree reports whether a theme with this name must not be offered.
func (c *Catalog) IsNonfree(name string) bool { return c.nonfree[plainName(name)] }

func plainName(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

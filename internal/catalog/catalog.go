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

type Catalog struct {
	source  Source
	others  []Other
	nonfree map[string]bool
	themes  []theme.Theme
}

func Load() (*Catalog, error) {
	f, err := Decode(embedded)
	if err != nil {
		return nil, err
	}
	return New(f), nil
}

func New(f File) *Catalog {
	c := &Catalog{source: f.Source, others: f.Others, nonfree: map[string]bool{}, themes: slices.Clone(f.Themes)}
	for _, n := range f.Nonfree {
		c.nonfree[plainName(n)] = true
	}
	for i := range c.themes {
		c.themes[i].Origin = theme.Builtin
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

func (c *Catalog) Popular() []theme.Theme {
	out := c.filter(func(t theme.Theme) bool { return t.Rank > 0 })
	sort.SliceStable(out, func(i, j int) bool { return out[i].Rank < out[j].Rank })
	return out
}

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

// Add ignores themes that aren't on the list of allowed downloads. A theme with
// no ID is looked up there by name. Nonfree themes and themes that would replace
// a built-in one are skipped.
//
// Add must not run at the same time as any other method.
func (c *Catalog) Add(themes []theme.Theme) {
	for _, t := range themes {
		if t.Origin != theme.Downloaded || c.IsNonfree(t.Name) {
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
		} else if c.themes[i].Origin != theme.Builtin {
			c.themes[i] = t
		}
	}
	c.sort()
}

// Like Add, it must not run at the same time as any other method.
func (c *Catalog) Drop(id string) {
	if i := c.index(id); i >= 0 && c.themes[i].Origin == theme.Downloaded {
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

func (c *Catalog) IsNonfree(name string) bool { return c.nonfree[plainName(name)] }

func plainName(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

package ui

import (
	"strings"

	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/store"
	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	allTab       = "all"
	favoritesTab = "favorites"
	mineTab      = "mine"
)

// tab is one list of themes. Adding one needs no other change.
type tab struct {
	ID, Title string
	Themes    func(query string) []theme.Theme
	Extra     func(query string) []actionRow // rows after the themes, usually nil
}

// actionRow is a row that opens something instead of showing a theme.
type actionRow struct {
	Label string
	Open  func() overlay
}

func buildTabs(c *catalog.Catalog, s *store.Store) []tab {
	popular := func(tone catalog.Tone) func(string) []theme.Theme {
		return func(q string) []theme.Theme {
			var list []theme.Theme
			for _, t := range c.Popular() {
				if t.Light == (tone == catalog.LightOnly) {
					list = append(list, t)
				}
			}
			return catalog.Match(list, q)
		}
	}
	search := func(tone catalog.Tone) func(string) []theme.Theme {
		return func(q string) []theme.Theme { return c.Search(q, catalog.Filter{Tone: tone}) }
	}
	// Favorites may no longer be in the catalog, so these search their own list.
	within := func(list func() []theme.Theme) func(string) []theme.Theme {
		return func(q string) []theme.Theme { return catalog.Match(list(), q) }
	}
	return []tab{
		// Dark and light are apart, because every step between them flashes.
		{ID: "popular-dark", Title: "Popular Dark", Themes: popular(catalog.DarkOnly)},
		{ID: "popular-light", Title: "Popular Light", Themes: popular(catalog.LightOnly)},
		{ID: allTab, Title: "All", Themes: func(q string) []theme.Theme {
			all := c.Search(q, catalog.Filter{})
			if q == "" {
				all = darkFirst(all)
			}
			return all
		}},
		{ID: "light", Title: "Light", Themes: search(catalog.LightOnly)},
		{ID: "dark", Title: "Dark", Themes: search(catalog.DarkOnly)},
		{ID: favoritesTab, Title: "Favorites", Themes: within(s.Favorites)},
		{ID: "recent", Title: "Recent", Themes: within(s.Recents)},
	}
}

func isPopular(id string) bool { return strings.HasPrefix(id, "popular-") }

// darkFirst keeps the order otherwise. It leaves one flash in a list, where
// a mixed one has hundreds.
func darkFirst(themes []theme.Theme) []theme.Theme {
	var dark, light []theme.Theme
	for _, t := range themes {
		if t.Light {
			light = append(light, t)
		} else {
			dark = append(dark, t)
		}
	}
	return append(dark, light...)
}

func emptyText(id string) string {
	switch id {
	case favoritesTab:
		return "No favorites yet. Press f on a theme to add one."
	case mineTab:
		return "Nothing here yet. Themes you make appear here."
	case "recent":
		return "No recent themes yet. Themes you use appear here."
	}
	return "No themes here."
}

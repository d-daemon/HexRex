package ui

import (
	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/store"
	"github.com/d-daemon/hexrex/internal/theme"
)

const (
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
	search := func(tone catalog.Tone) func(string) []theme.Theme {
		return func(q string) []theme.Theme { return c.Search(q, catalog.Filter{Tone: tone}) }
	}
	// Favorites may no longer be in the catalog, so these search their own list.
	within := func(list func() []theme.Theme) func(string) []theme.Theme {
		return func(q string) []theme.Theme { return catalog.Match(list(), q) }
	}
	return []tab{
		{ID: "popular", Title: "Popular", Themes: within(c.Popular)},
		{ID: "all", Title: "All", Themes: search(catalog.AnyTone)},
		{ID: "light", Title: "Light", Themes: search(catalog.LightOnly)},
		{ID: "dark", Title: "Dark", Themes: search(catalog.DarkOnly)},
		{ID: favoritesTab, Title: "Favorites", Themes: within(s.Favorites)},
		{ID: "recent", Title: "Recent", Themes: within(s.Recents)},
	}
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

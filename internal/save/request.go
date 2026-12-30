// Package save plans a save, hands it to the Lua plugin, and checks what Rex
// did with it.
package save

import (
	"context"
	"time"

	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/theme"
)

// Slots holds the IDs of the themes in use. An empty one is unknown.
type Slots struct{ Light, Dark string }

// State is what Rex has at one moment.
type State struct {
	Slots
	Scheme      string // Rex's Color Scheme: auto, light, dark, or empty if unknown
	Visible     string // which of light and dark it shows now, or empty if unknown
	Themes      []rex.SavedTheme
	ThemesKnown bool
}

// Known reports whether both slots could be read.
func (s State) Known() bool { return s.Light != "" && s.Dark != "" }

// Read asks Rex for its state. What can't be read stays empty. The client may
// be nil.
func Read(ctx context.Context, c rex.Client) State {
	var s State
	if c == nil {
		return s
	}
	s.Light, s.Dark, _ = c.CurrentThemes(ctx) // with an error, one can still be set
	s.Scheme, s.Visible = c.Appearance(ctx)
	themes, err := c.CustomThemes(ctx)
	s.Themes, s.ThemesKnown = themes, err == nil
	return s
}

// Find returns the ID of a theme in Rex with the same colors. For a theme the
// user made, that means every color, or a small change would never be saved.
func (s State) Find(t theme.Theme) (id string, ok bool) {
	id, exact := s.nearest(t)
	return id, exact || id != "" && t.Origin != theme.Mine
}

// nearest prefers a theme with exactly the same colors. If there's none, the
// background, text and terminal colors are enough.
func (s State) nearest(t theme.Theme) (id string, exact bool) {
	for _, x := range s.Themes {
		if !sameColors(x, t) {
			continue
		}
		c := x.Colors
		if x.AllColors && c.Cursor == t.Cursor && c.CursorText == t.CursorText && c.SelectionBG == t.SelectionBG && c.SelectionFG == t.SelectionFG {
			return x.ID, true
		}
		if id == "" {
			id = x.ID
		}
	}
	return id, false
}

// SameName reports whether Rex already has a different theme by this name.
func (s State) SameName(t theme.Theme) bool {
	if _, same := s.Find(t); same {
		return false
	}
	for _, x := range s.Themes {
		if x.Name == FileName(t) {
			return true
		}
	}
	return false
}

func (s State) holds(id string, t theme.Theme) bool {
	for _, x := range s.Themes {
		if x.ID == id && sameColors(x, t) {
			return true
		}
	}
	return false
}

func sameColors(x rex.SavedTheme, t theme.Theme) bool {
	c := x.Colors
	return c.Name != "" && c.Background == t.Background && c.Foreground == t.Foreground && c.ANSI == t.ANSI
}

// Request is one step: what a single key press asks Rex to do.
type Request struct {
	BlockID string // HexRex's own pane
	Created time.Time
	Imports []string
	Light   string // ID to set after the imports, or empty
	Dark    string
	Scheme  string // Color Scheme to set at the end, or empty

	// Not written to pending.json:
	Before    Slots        // both slots when the menu opened
	WantLight *theme.Theme // what the slot should hold at the end; nil means as before
	WantDark  *theme.Theme
	OldScheme string // for putting Scheme back; empty if unknown

	twoSteps bool // a new theme goes in the other slot, which takes a second step
	second   bool
}

// PutsBack reports whether this step only restores the original themes.
func (r Request) PutsBack() bool { return r.WantLight == nil && r.WantDark == nil }

// Plan makes the first step, and writes the theme files it needs. A nil theme
// means that slot must not change.
func Plan(dir string, s State, light, dark *theme.Theme) (Request, error) {
	r := Request{Before: s.Slots, WantLight: light, WantDark: dark}
	for _, slot := range []struct {
		light bool
		want  *theme.Theme
		id    *string
	}{{true, light, &r.Light}, {false, dark, &r.Dark}} {
		if slot.want == nil {
			continue
		}
		if id, ok := s.Find(*slot.want); ok {
			*slot.id = id
			continue
		}
		path, err := writeTheme(dir, *slot.want)
		if err != nil {
			return Request{}, err
		}
		r.Imports = append(r.Imports, path)
		if slot.want.Light == slot.light {
			continue
		}
		// Rex puts it in the slot that matches its colors. Its ID, which the
		// chosen slot needs, isn't known until then.
		r.twoSteps = true
		if slot.light && dark == nil {
			r.Dark = s.Dark
		} else if !slot.light && light == nil {
			r.Light = s.Light
		}
	}
	return r, nil
}

// MakeVisible adds a change of Rex's Color Scheme, if the light or dark theme
// wouldn't show without it.
func (r *Request) MakeVisible(s State, light bool) {
	want := "dark"
	if light {
		want = "light"
	}
	if s.Visible != want {
		r.Scheme, r.OldScheme = want, s.Scheme
	}
}

// putBack makes a step that restores both slots, and the Color Scheme if this
// step changes it.
func (r Request) putBack() *Request {
	return &Request{BlockID: r.BlockID, Before: r.Before, Light: r.Before.Light, Dark: r.Before.Dark, Scheme: r.OldScheme}
}

// Apply does a step directly. It needs Remote Control.
func Apply(ctx context.Context, c rex.Client, r Request) error {
	if c == nil {
		return rex.ErrNotFound
	}
	for _, path := range r.Imports {
		if err := c.Import(ctx, path); err != nil {
			return err
		}
	}
	if r.Light != "" {
		if err := c.SetSlot(ctx, true, r.Light); err != nil {
			return err
		}
	}
	if r.Dark != "" {
		if err := c.SetSlot(ctx, false, r.Dark); err != nil {
			return err
		}
	}
	if r.Scheme != "" {
		return c.SetScheme(ctx, r.Scheme)
	}
	return nil
}

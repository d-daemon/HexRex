// Package rextest has an in-memory rex.Client for tests.
package rextest

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/theme"
)

// Fake copies how Rex 1.0.1 was seen to behave. Set the fields before use, or
// inside Update.
type Fake struct {
	Panes       []rex.Pane
	Light, Dark string
	Themes      []rex.SavedTheme
	Scheme      string           // "" means "auto"
	MacLight    bool             // macOS is in light mode
	Remote      rex.State        // Off makes Import, SetSlot and SetScheme fail
	Fail        map[string]error // method name to the error it returns

	mu    sync.Mutex
	calls []string
	made  int
}

var _ rex.Client = (*Fake)(nil)

// Calls lists the calls so far, such as "SetSlot light ID".
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// Update changes the fields while other goroutines use the fake.
func (f *Fake) Update(change func(*Fake)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

// begin locks the fake and logs a call. The caller must unlock it.
func (f *Fake) begin(ctx context.Context, method, detail string) error {
	f.mu.Lock()
	if detail != "" {
		detail = " " + detail
	}
	f.calls = append(f.calls, method+detail)
	if err := ctx.Err(); err != nil {
		return err
	}
	return f.Fail[method]
}

func (f *Fake) PanesInWindow(ctx context.Context, session, window string) ([]rex.Pane, error) {
	err := f.begin(ctx, "PanesInWindow", session+" "+window)
	defer f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return slices.Clone(f.Panes), nil
}

func (f *Fake) CurrentThemes(ctx context.Context) (light, dark string, err error) {
	err = f.begin(ctx, "CurrentThemes", "")
	defer f.mu.Unlock()
	if err != nil {
		return "", "", err
	}
	return f.Light, f.Dark, nil
}

func (f *Fake) CustomThemes(ctx context.Context) ([]rex.SavedTheme, error) {
	err := f.begin(ctx, "CustomThemes", "")
	defer f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	out := slices.Clone(f.Themes)
	for i := range out {
		out[i].Colors.Extra = maps.Clone(out[i].Colors.Extra)
	}
	return out, nil
}

// Import reads a Ghostty file and picks its slot. The file name becomes the
// theme's name. Importing an identical file again adds nothing.
func (f *Fake) Import(ctx context.Context, path string) error {
	err := f.begin(ctx, "Import", path)
	defer f.mu.Unlock()
	if err != nil {
		return err
	}
	if f.Remote == rex.Off {
		return rex.ErrRemoteControlOff
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	t, err := theme.ParseGhostty(filepath.Base(path), file)
	if err != nil {
		return err
	}
	saved := rex.SavedTheme{Name: t.Name, Appearance: "dark", AllColors: true, Colors: theme.Theme{
		Name: t.Name, Background: t.Background, Foreground: t.Foreground, Cursor: t.Cursor, ANSI: t.ANSI, Extra: t.Extra,
		CursorText: t.CursorText, SelectionBG: t.SelectionBG, SelectionFG: t.SelectionFG,
	}}
	slot := &f.Dark
	if t.Light {
		saved.Appearance, slot = "light", &f.Light
	}
	for _, old := range f.Themes {
		if old.Name == saved.Name && sameColors(old.Colors, saved.Colors) {
			*slot = old.ID
			return nil
		}
	}
	f.made++
	saved.ID = fmt.Sprintf("FAKE-%d", f.made)
	f.Themes = append(f.Themes, saved)
	*slot = saved.ID
	return nil
}

func sameColors(a, b theme.Theme) bool {
	return a.Background == b.Background && a.Foreground == b.Foreground && a.Cursor == b.Cursor && a.CursorText == b.CursorText &&
		a.SelectionBG == b.SelectionBG && a.SelectionFG == b.SelectionFG && a.ANSI == b.ANSI && maps.Equal(a.Extra, b.Extra)
}

func (f *Fake) SetSlot(ctx context.Context, light bool, id string) error {
	name, slot := "dark", &f.Dark
	if light {
		name, slot = "light", &f.Light
	}
	err := f.begin(ctx, "SetSlot", name+" "+id)
	defer f.mu.Unlock()
	if err != nil {
		return err
	}
	if f.Remote == rex.Off {
		return rex.ErrRemoteControlOff
	}
	*slot = id
	return nil
}

// Appearance returns nothing if Fail has an error for it.
func (f *Fake) Appearance(ctx context.Context) (scheme, visible string) {
	err := f.begin(ctx, "Appearance", "")
	defer f.mu.Unlock()
	switch {
	case err != nil:
		return "", ""
	case f.Scheme == "light" || f.Scheme == "dark":
		return f.Scheme, f.Scheme
	case f.MacLight:
		return "auto", "light"
	}
	return "auto", "dark"
}

func (f *Fake) SetScheme(ctx context.Context, scheme string) error {
	err := f.begin(ctx, "SetScheme", scheme)
	defer f.mu.Unlock()
	if err != nil {
		return err
	}
	if f.Remote == rex.Off {
		return rex.ErrRemoteControlOff
	}
	f.Scheme = scheme
	return nil
}

func (f *Fake) RemoteControl(ctx context.Context) (rex.State, error) {
	err := f.begin(ctx, "RemoteControl", "")
	defer f.mu.Unlock()
	return f.Remote, err
}

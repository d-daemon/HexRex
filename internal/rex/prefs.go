package rex

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	prefsDomain     = "com.superlogical.rex"
	lightThemeKey   = "Workspace.lightThemeID"
	darkThemeKey    = "Workspace.darkThemeID"
	customThemesKey = "Workspace.customThemes"
	appearanceKey   = "Workspace.appearance" // missing until someone changes it
)

// value is a top-level setting. ok is false for types HexRex doesn't read.
type value struct {
	bytes []byte
	text  bool
	ok    bool
}

// prefs reads Rex's settings fresh. The .plist file itself can be out of
// date, because macOS keeps newer values in memory.
func (c *client) prefs(ctx context.Context) (map[string]value, error) {
	r, err := run(ctx, c.opts.Timeout, c.opts.DefaultsPath, "export", prefsDomain, "-")
	if err != nil {
		return nil, err
	}
	if r.code != 0 {
		return nil, fmt.Errorf("%w: %s", ErrPrefsUnknown, r.stderr)
	}
	m, err := readPlist(r.stdout)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPrefsUnknown, err)
	}
	return m, nil
}

// readPlist reads the text and data values of the top-level dictionary. It
// skips everything nested, because a nested key could share a name.
func readPlist(b []byte) (map[string]value, error) {
	d := xml.NewDecoder(bytes.NewReader(b))
	for _, want := range []string{"plist", "dict"} {
		for {
			t, err := d.Token()
			if err != nil {
				return nil, err
			}
			if s, ok := t.(xml.StartElement); ok {
				if s.Name.Local != want {
					return nil, fmt.Errorf("found <%.20s> instead of <%s>", s.Name.Local, want)
				}
				break
			}
		}
	}
	out, key, haveKey := map[string]value{}, "", false
	for {
		t, err := d.Token()
		if err != nil {
			return nil, err
		}
		switch t := t.(type) {
		case xml.EndElement:
			return out, nil // the decoder checks that this closes the dictionary
		case xml.StartElement:
			kind := t.Name.Local
			if kind != "key" && kind != "string" && kind != "data" {
				if err := d.Skip(); err != nil {
					return nil, err
				}
				if haveKey {
					out[key] = value{}
				}
				haveKey = false
				continue
			}
			var s string
			if err := d.DecodeElement(&s, &t); err != nil {
				return nil, err
			}
			switch {
			case kind == "key":
				key, haveKey = s, true
				continue
			case !haveKey:
				return nil, errors.New("a value has no key")
			case kind == "string":
				out[key] = value{[]byte(s), true, true}
			default:
				raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(s), ""))
				out[key] = value{raw, false, err == nil}
			}
			haveKey = false
		}
	}
}

func (c *client) CurrentThemes(ctx context.Context) (light, dark string, err error) {
	m, err := c.prefs(ctx)
	if err != nil {
		return "", "", err
	}
	get := func(key string) string {
		if v := m[key]; v.ok && v.text && usable(string(v.bytes)) {
			return string(v.bytes)
		}
		err = fmt.Errorf("%w: %s", ErrPrefsUnknown, key)
		return ""
	}
	light, dark = get(lightThemeKey), get(darkThemeKey)
	return light, dark, err
}

func (c *client) Appearance(ctx context.Context) (scheme, visible string) {
	m, err := c.prefs(ctx)
	if err != nil {
		return "", ""
	}
	v, present := m[appearanceKey]
	switch s := string(v.bytes); {
	case present && v.text && (s == "light" || s == "dark"):
		return s, s
	case present && !(v.text && (s == "auto" || s == "system")):
		return "", ""
	}
	// Rex follows macOS, which stores this only while it's dark.
	r, err := run(ctx, c.opts.Timeout, c.opts.DefaultsPath, "read", "-g", "AppleInterfaceStyle")
	switch {
	case err == nil && r.code == 0 && strings.TrimSpace(string(r.stdout)) == "Dark":
		return "auto", "dark"
	case err == nil && r.code != 0 && strings.Contains(string(r.rawStderr), "does not exist"):
		return "auto", "light"
	}
	return "auto", ""
}

func (c *client) CustomThemes(ctx context.Context) ([]SavedTheme, error) {
	m, err := c.prefs(ctx)
	if err != nil {
		return nil, err
	}
	v, present := m[customThemesKey]
	if !present {
		return nil, nil // likely nobody saved a theme yet
	}
	var entries []json.RawMessage
	if !v.ok || json.Unmarshal(v.bytes, &entries) != nil || entries == nil {
		return nil, fmt.Errorf("%w: %s", ErrPrefsUnknown, customThemesKey)
	}
	var out []SavedTheme
	for _, raw := range entries {
		var e struct {
			ID, Name, Appearance string
			Palette              json.RawMessage
		}
		if json.Unmarshal(raw, &e) != nil || !usable(e.ID) {
			continue
		}
		s := SavedTheme{ID: e.ID, Name: theme.CleanText(e.Name), Appearance: theme.CleanText(e.Appearance)}
		if colors, all, ok := readPalette(e.Palette); ok {
			s.Colors, s.AllColors = colors, all
			s.Colors.Name = s.Name
		}
		out = append(out, s)
	}
	return out, nil
}

type component struct {
	Red, Green, Blue *float64
	ColorSpace       string
}

func (c *component) rgb() (theme.RGB, bool) {
	if c == nil || c.ColorSpace != "" && c.ColorSpace != "srgb" {
		return theme.RGB{}, false
	}
	var out [3]uint8
	for i, v := range []*float64{c.Red, c.Green, c.Blue} {
		if v == nil || !(*v >= 0 && *v <= 1) {
			return theme.RGB{}, false
		}
		out[i] = uint8(math.Round(*v * 255))
	}
	return theme.RGB{R: out[0], G: out[1], B: out[2]}, true
}

// readPalette returns false unless it could read the background, foreground,
// cursor and all 16 ANSI colors. A failed read must not look like black.
func readPalette(raw json.RawMessage) (t theme.Theme, all, ok bool) {
	var p struct {
		Background, Foreground, Cursor                       *component
		CursorText, SelectionBackground, SelectionForeground *component
		ANSI                                                 []*component
		PaletteGenerate                                      bool
		PaletteBase                                          map[string]*component
	}
	if json.Unmarshal(raw, &p) != nil || len(p.ANSI) != len(t.ANSI) {
		return theme.Theme{}, false, false
	}
	good := true
	set := func(to *theme.RGB, from *component) {
		c, ok := from.rgb()
		*to, good = c, good && ok
	}
	set(&t.Background, p.Background)
	set(&t.Foreground, p.Foreground)
	set(&t.Cursor, p.Cursor)
	for i := range t.ANSI {
		set(&t.ANSI[i], p.ANSI[i])
	}
	if !p.PaletteGenerate { // otherwise Rex works out these shades itself
		for k, from := range p.PaletteBase {
			n, err := strconv.Atoi(k)
			if err != nil || n < 16 || n > 255 {
				continue
			}
			var c theme.RGB
			set(&c, from)
			if t.Extra == nil {
				t.Extra = map[int]theme.RGB{}
			}
			t.Extra[n] = c
		}
	}
	if !good {
		return theme.Theme{}, false, false
	}
	// These three only help to tell similar themes apart, so they may be missing.
	all = true
	for to, from := range map[*theme.RGB]*component{&t.CursorText: p.CursorText, &t.SelectionBG: p.SelectionBackground, &t.SelectionFG: p.SelectionForeground} {
		c, ok := from.rgb()
		*to, all = c, all && ok
	}
	return t, all, true
}

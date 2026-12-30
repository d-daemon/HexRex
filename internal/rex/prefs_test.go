package rex

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/d-daemon/hexrex/internal/theme"
)

func text(key, v string) string {
	return "<key>" + key + "</key><string>" + strings.NewReplacer("&", "&amp;", "<", "&lt;").Replace(v) + "</string>"
}

func data(key, v string) string {
	b := base64.StdEncoding.EncodeToString([]byte(v))
	var lines []string
	for len(b) > 60 {
		lines, b = append(lines, b[:60]), b[60:]
	}
	return "<key>" + key + "</key>\n<data>\n\t" + strings.Join(append(lines, b), "\n\t") + "\n</data>"
}

func (f *fakes) prefs(body ...string) {
	f.on(reply{Out: `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>` + strings.Join(body, "\n") + `</dict></plist>`}, "defaults", "export", "com.superlogical.rex", "-")
}

const (
	lightKey  = "Workspace.lightThemeID"
	darkKey   = "Workspace.darkThemeID"
	themesKey = "Workspace.customThemes"
)

func TestCurrentThemes(t *testing.T) {
	nested := "<key>Other</key><dict>" + text(lightKey, "nested") + text(darkKey, "nested") + "</dict><key>List</key><array><string>x</string></array><key>On</key><true/>"
	for name, tc := range map[string]struct {
		body        []string
		light, dark string
		bad         bool
	}{
		"both":       {[]string{nested, text(lightKey, "L&1"), "<key>N</key><integer>4</integer>", text(darkKey, "D")}, "L&1", "D", false},
		"no light":   {[]string{nested, text(darkKey, "D")}, "", "D", true},
		"no dark":    {[]string{text(lightKey, "L")}, "L", "", true},
		"none":       {[]string{nested}, "", "", true},
		"a number":   {[]string{text(lightKey, "L"), "<key>" + darkKey + "</key><integer>5</integer>"}, "L", "", true},
		"empty text": {[]string{text(lightKey, ""), text(darkKey, "D")}, "", "D", true},
		"control":    {[]string{text(lightKey, "L"), text(darkKey, "D\u009bx")}, "L", "", true},
	} {
		f := newFakes(t)
		f.prefs(tc.body...)
		light, dark, err := f.client().CurrentThemes(bg(t))
		if light != tc.light || dark != tc.dark || errors.Is(err, ErrPrefsUnknown) != tc.bad || !tc.bad && err != nil {
			t.Errorf("%s: %q, %q, %v", name, light, dark, err)
		}
		f.calls()
	}
}

func TestBrokenExport(t *testing.T) {
	for name, r := range map[string]reply{
		"empty": {}, "not XML": {Out: "hello"}, "cut short": {Out: `<plist><dict>` + text(lightKey, "L") + text(darkKey, "D")}, "a list": {Out: `<plist><array/></plist>`},
	} {
		f := newFakes(t)
		f.on(r, "defaults", "export", "com.superlogical.rex", "-")
		c := f.client()
		if l, d, err := c.CurrentThemes(bg(t)); !errors.Is(err, ErrPrefsUnknown) || l+d != "" {
			t.Errorf("%s: %q, %q, %v", name, l, d, err)
		}
		if got, err := c.CustomThemes(bg(t)); !errors.Is(err, ErrPrefsUnknown) || got != nil {
			t.Errorf("%s: themes %v, %v", name, got, err)
		}
	}
	f := newFakes(t)
	f.opts.Timeout = 300 * time.Millisecond
	f.on(reply{Delay: 3 * time.Second}, "defaults", "export", "com.superlogical.rex", "-")
	if l, d, err := f.client().CurrentThemes(bg(t)); err == nil || l+d != "" {
		t.Errorf("timeout: %q, %q, %v", l, d, err)
	}
	f.on(reply{Code: 1, Err: "no domain"}, "defaults", "export", "com.superlogical.rex", "-")
	if _, _, err := f.client().CurrentThemes(bg(t)); err == nil {
		t.Error("a failed export gave no error")
	}
}

func color(r, g, b float64) map[string]any {
	return map[string]any{"red": r, "green": g, "blue": b, "alpha": 1, "colorSpace": "srgb"}
}

func entry(id, name string, edit func(p map[string]any)) map[string]any {
	ansi := []any{}
	for i := range 16 {
		ansi = append(ansi, color(float64(i)/255, 0, 1))
	}
	p := map[string]any{
		"background": color(0, 0.5, 1), "foreground": color(1, 1, 1), "cursor": color(0.2, 0.4, 0.6), "ansi": ansi,
		"cursorText": color(0, 0, 0), "selectionBackground": color(1, 0, 0), "selectionForeground": color(0, 1, 0),
		"paletteGenerate": false, "paletteHarmonious": false,
	}
	if edit != nil {
		edit(p)
	}
	return map[string]any{"id": id, "name": name, "appearance": "dark", "createdAt": 1, "source": map[string]any{}, "palette": p}
}

func themesJSON(entries ...any) string {
	b, _ := json.Marshal(entries)
	return string(b)
}

func TestCustomThemes(t *testing.T) {
	js := themesJSON(
		entry("1", "One\x1b[31m", func(p map[string]any) {
			p["paletteBase"] = map[string]any{"16": color(1, 0, 0), "255": color(0, 1, 0), "3": color(1, 1, 1)}
		}),
		"not a theme", map[string]any{"name": "no id"},
		entry("2", "Generated", func(p map[string]any) {
			p["paletteGenerate"] = true
			p["paletteBase"] = map[string]any{"16": color(1, 0, 0)}
		}),
		map[string]any{"id": "3", "name": "Bare"},
	)
	for kind, body := range map[string]string{"data": data(themesKey, js), "text": text(themesKey, js)} {
		f := newFakes(t)
		f.prefs(body)
		got, err := f.client().CustomThemes(bg(t))
		if err != nil || len(got) != 3 {
			t.Fatalf("%s: %d themes, %v", kind, len(got), err)
		}
		one := got[0]
		if one.ID != "1" || one.Appearance != "dark" || strings.Contains(one.Name, "\x1b") || one.Colors.Name != one.Name {
			t.Errorf("%s: %+v", kind, one)
		}
		c := one.Colors
		if c.Background != (theme.RGB{G: 128, B: 255}) || c.Cursor != (theme.RGB{R: 51, G: 102, B: 153}) || c.ANSI[15] != (theme.RGB{R: 15, B: 255}) {
			t.Errorf("%s: colors %+v", kind, c)
		}
		if len(c.Extra) != 2 || c.Extra[16] != (theme.RGB{R: 255}) || c.Extra[255] != (theme.RGB{G: 255}) {
			t.Errorf("%s: extra %v", kind, c.Extra)
		}
		if got[1].Colors.Name == "" || got[1].Colors.Extra != nil {
			t.Errorf("%s: a generated palette gave %v", kind, got[1].Colors.Extra)
		}
		if got[2].Name != "Bare" || got[2].Colors.Name != "" {
			t.Errorf("%s: %+v", kind, got[2])
		}
	}
}

func TestUnreadableColorsAreNotBlack(t *testing.T) {
	for name, edit := range map[string]func(map[string]any){
		"too large":     func(p map[string]any) { p["background"] = color(1.2, 0, 0) },
		"negative":      func(p map[string]any) { p["cursor"] = color(-0.1, 0, 0) },
		"no component":  func(p map[string]any) { p["foreground"] = map[string]any{"red": 1, "green": 1} },
		"15 colors":     func(p map[string]any) { p["ansi"] = p["ansi"].([]any)[:15] },
		"other space":   func(p map[string]any) { c := color(1, 0, 0); c["colorSpace"] = "displayP3"; p["background"] = c },
		"text":          func(p map[string]any) { p["background"] = "#000000" },
		"no background": func(p map[string]any) { delete(p, "background") },
	} {
		f := newFakes(t)
		f.prefs(data(themesKey, themesJSON(entry("1", "One", edit))))
		got, err := f.client().CustomThemes(bg(t))
		if err != nil || len(got) != 1 || got[0].Name != "One" || got[0].Colors.Name != "" || got[0].Colors.ANSI != ([16]theme.RGB{}) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestCustomThemesMissingOrStrange(t *testing.T) {
	f := newFakes(t)
	f.prefs(text(lightKey, "L"))
	if got, err := f.client().CustomThemes(bg(t)); err != nil || len(got) != 0 {
		t.Errorf("missing: %v, %v", got, err)
	}
	for name, body := range map[string]string{
		"object": data(themesKey, `{"a":1}`), "null": data(themesKey, `null`), "text": text(themesKey, "x"), "number": fmt.Sprintf("<key>%s</key><integer>1</integer>", themesKey),
		"bad base64": "<key>" + themesKey + "</key><data>***</data>",
	} {
		f.prefs(body)
		if got, err := f.client().CustomThemes(bg(t)); !errors.Is(err, ErrPrefsUnknown) || got != nil {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
}

func TestAppearance(t *testing.T) {
	none := reply{Code: 1, Err: "The domain/default pair of (kCFPreferencesAnyApplication, AppleInterfaceStyle) does not exist"}
	for name, tc := range map[string]struct {
		body            string
		mac             reply
		scheme, visible string
	}{
		"never set, dark Mac":  {"", reply{Out: "Dark\n"}, "auto", "dark"},
		"never set, light Mac": {"", none, "auto", "light"},
		"auto":                 {text(appearanceKey, "auto"), reply{Out: "Dark\n"}, "auto", "dark"},
		"light on a dark Mac":  {text(appearanceKey, "light"), reply{Out: "Dark\n"}, "light", "light"},
		"dark on a light Mac":  {text(appearanceKey, "dark"), none, "dark", "dark"},
		"an unknown word":      {text(appearanceKey, "sepia"), none, "", ""},
		"a number":             {"<key>" + appearanceKey + "</key><integer>1</integer>", none, "", ""},
		"macOS can't say":      {"", reply{Code: 1, Err: "something else"}, "auto", ""},
	} {
		f := newFakes(t)
		f.prefs(tc.body)
		f.on(tc.mac, "defaults", "read", "-g", "AppleInterfaceStyle")
		if scheme, visible := f.client().Appearance(bg(t)); scheme != tc.scheme || visible != tc.visible {
			t.Errorf("%s: %q, %q", name, scheme, visible)
		}
	}
	f := newFakes(t)
	f.on(reply{Code: 1, Err: "no domain"}, "defaults", "export", "com.superlogical.rex", "-")
	if scheme, visible := f.client().Appearance(bg(t)); scheme+visible != "" {
		t.Errorf("without settings: %q, %q", scheme, visible)
	}
}

package save

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/rex/rextest"
	"github.com/d-daemon/hexrex/internal/theme"
)

func made(id, name string, light bool) *theme.Theme {
	t := theme.Theme{ID: id, Name: name, Light: light, Background: theme.RGB{R: 10, G: uint8(len(id))}, Foreground: theme.RGB{R: 230, G: 230, B: 230}}
	if light {
		t.Background, t.Foreground = t.Foreground, t.Background
	}
	for i := range t.ANSI {
		t.ANSI[i] = theme.RGB{R: uint8(i * 9), G: uint8(len(name))}
	}
	return &t
}

func inRex(id string, t *theme.Theme) rex.SavedTheme {
	return rex.SavedTheme{ID: id, Name: "Other name", Colors: theme.Theme{Name: "Other name", Background: t.Background, Foreground: t.Foreground, ANSI: t.ANSI}}
}

func newFake(themes ...rex.SavedTheme) *rextest.Fake {
	return &rextest.Fake{Light: "old-light", Dark: "old-dark", Fail: map[string]error{}, Themes: themes}
}

// plugin does what lua/hexrex.lua does with pending.json, except for the
// parts that skip names.
func plugin(t *testing.T, dir string, f *rextest.Fake, skip string) {
	t.Helper()
	b, err := os.ReadFile(pendingPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Imports     []string
		Light, Dark string
		Scheme      string
	}
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	os.Remove(pendingPath(dir))
	ctx := context.Background()
	if skip != "imports" {
		for _, path := range p.Imports {
			if err := f.Import(ctx, path); err != nil {
				t.Fatal(err)
			}
		}
	}
	if p.Light != "" && skip != "slots" && skip != "light" {
		f.SetSlot(ctx, true, p.Light)
	}
	if p.Dark != "" && skip != "slots" && skip != "dark" {
		f.SetSlot(ctx, false, p.Dark)
	}
	if p.Scheme != "" && skip != "scheme" {
		f.SetScheme(ctx, p.Scheme)
	}
}

func step(t *testing.T, dir string, f *rextest.Fake, r Request, skip string) Result {
	t.Helper()
	r.BlockID, r.Created = "block:own", time.Now()
	if err := WritePending(dir, r); err != nil {
		t.Fatal(err)
	}
	plugin(t, dir, f, skip)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	res, err := Confirm(ctx, f, r)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestSaves(t *testing.T) {
	dark, light := made("night", "Night", false), made("day-1", "Day", true)
	haveDark, haveLight := inRex("R-DARK", dark), inRex("R-LIGHT", light)
	for name, c := range map[string]struct {
		have        []rex.SavedTheme
		light, dark *theme.Theme
		imports     int
		steps       int
		want        Slots
	}{
		"new dark":              {nil, nil, dark, 1, 1, Slots{"old-light", "FAKE-1"}},
		"new light":             {nil, light, nil, 1, 1, Slots{"FAKE-1", "old-dark"}},
		"known dark":            {[]rex.SavedTheme{haveDark}, nil, dark, 0, 1, Slots{"old-light", "R-DARK"}},
		"new dark as light":     {nil, dark, nil, 1, 2, Slots{"FAKE-1", "old-dark"}},
		"new light as dark":     {nil, nil, light, 1, 2, Slots{"old-light", "FAKE-1"}},
		"known dark as light":   {[]rex.SavedTheme{haveDark}, dark, nil, 0, 1, Slots{"R-DARK", "old-dark"}},
		"new pair":              {nil, light, dark, 2, 1, Slots{"FAKE-1", "FAKE-2"}},
		"pair with known light": {[]rex.SavedTheme{haveLight}, light, dark, 1, 1, Slots{"R-LIGHT", "FAKE-1"}},
		"known pair":            {[]rex.SavedTheme{haveLight, haveDark}, light, dark, 0, 1, Slots{"R-LIGHT", "R-DARK"}},
	} {
		dir, f := t.TempDir(), newFake(c.have...)
		r, err := Plan(dir, Read(context.Background(), f), c.light, c.dark)
		if err != nil || len(r.Imports) != c.imports {
			t.Fatalf("%s: %v, %d imports", name, err, len(r.Imports))
		}
		res := step(t, dir, f, r, "")
		if c.steps == 2 {
			if res.Status != NeedsStep || res.After != (Slots{"old-light", "old-dark"}) || len(res.Next.Imports) != 0 {
				t.Errorf("%s: after step 1: %+v", name, res)
				continue
			}
			res = step(t, dir, f, *res.Next, "")
		}
		if res.Status != Done || res.After != c.want || res.Next != nil {
			t.Errorf("%s: %+v, want %v", name, res, c.want)
		}
	}
}

func TestFailuresPutBack(t *testing.T) {
	dark, light := made("night", "Night", false), made("day-1", "Day", true)
	old := Slots{"old-light", "old-dark"}
	for name, c := range map[string]struct {
		light, dark *theme.Theme
		have        []rex.SavedTheme
		skip        [2]string
		disturb     func(*rextest.Fake) // after the first step
		first       Status
	}{
		"import ignored":                {nil, dark, nil, [2]string{"imports"}, nil, Failed},
		"slot ignored twice":            {nil, dark, []rex.SavedTheme{inRex("R", dark)}, [2]string{"slots", "slots"}, nil, NeedsStep},
		"put-back ignored":              {dark, nil, nil, [2]string{"slots", "slots"}, nil, NeedsStep},
		"half a pair":                   {light, dark, []rex.SavedTheme{inRex("R", light)}, [2]string{"imports"}, nil, Failed},
		"second step does only half":    {dark, nil, nil, [2]string{"", "light"}, nil, NeedsStep},
		"another theme chosen meantime": {nil, dark, []rex.SavedTheme{inRex("R", dark)}, [2]string{"slots", "slots"}, func(f *rextest.Fake) { f.Light = "surprise" }, NeedsStep},
	} {
		dir, f := t.TempDir(), newFake(c.have...)
		r, err := Plan(dir, Read(context.Background(), f), c.light, c.dark)
		if err != nil {
			t.Fatal(err)
		}
		res := step(t, dir, f, r, c.skip[0])
		if res.Status != c.first {
			t.Errorf("%s: %+v", name, res)
			continue
		}
		if c.disturb != nil {
			f.Update(c.disturb)
		}
		if res.Status == NeedsStep {
			if res = step(t, dir, f, *res.Next, c.skip[1]); res.Status != Failed {
				t.Errorf("%s: a second attempt gave %+v", name, res)
			}
		}
		if now := (Slots{f.Light, f.Dark}); now != old && res.Next == nil {
			t.Errorf("%s: slots are %v and there's no way back", name, now)
		}
		if res.Next != nil {
			if !res.Next.PutsBack() {
				t.Errorf("%s: the last step isn't a put-back", name)
			}
			if again := step(t, dir, f, *res.Next, "slots"); again.Status != Failed || again.Next == nil {
				t.Errorf("%s: an ignored put-back gave %+v", name, again)
			}
			if res = step(t, dir, f, *res.Next, ""); res.Status != Done {
				t.Errorf("%s: put-back gave %+v", name, res)
			}
		}
		if now := (Slots{f.Light, f.Dark}); now != old {
			t.Errorf("%s: ends with %v", name, now)
		}
	}
}

func TestRexPicksTheOtherSlot(t *testing.T) {
	// Rex decides by its own rule whether a theme is light.
	dir, f, odd := t.TempDir(), newFake(), made("odd", "Odd", false)
	r, err := Plan(dir, Read(context.Background(), f), nil, odd)
	if err != nil {
		t.Fatal(err)
	}
	f.Themes, f.Light = []rex.SavedTheme{inRex("R", odd)}, "R"
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	res, _ := Confirm(ctx, f, r)
	if res.Status != NeedsStep {
		t.Fatalf("%+v", res)
	}
	if res = step(t, dir, f, *res.Next, ""); res.Status != Done || f.Light != "old-light" || f.Dark != "R" {
		t.Errorf("%+v, light %s, dark %s", res, f.Light, f.Dark)
	}
}

func TestUnreadable(t *testing.T) {
	dark := made("night", "Night", false)
	for name, hide := range map[string]func(*rextest.Fake){
		"themes in use": func(f *rextest.Fake) { f.NoSlots = true }, "saved themes": func(f *rextest.Fake) { f.NoThemes = true },
		"everything": func(f *rextest.Fake) { f.Fail["Settings"] = errors.New("no settings") },
	} {
		dir, f := t.TempDir(), newFake()
		r, _ := Plan(dir, Read(context.Background(), f), nil, dark)
		hide(f)
		if res := step(t, dir, f, r, ""); res.Status != Unverified || res.Next != nil {
			t.Errorf("%s: %+v", name, res)
		}
	}
	// Unknown at the start: the other slot can't be checked, the chosen one can.
	dir, f := t.TempDir(), newFake()
	f.NoSlots = true
	s := Read(context.Background(), f)
	if s.Known() {
		t.Error("the slots aren't known")
	}
	r, _ := Plan(dir, s, nil, dark)
	f.NoSlots = false
	if res := step(t, dir, f, r, ""); res.Status != Done {
		t.Errorf("%+v", res)
	}
	if res, _ := Confirm(context.Background(), nil, r); res.Status != Unverified {
		t.Errorf("no client: %+v", res)
	}
	if s := Read(context.Background(), nil); s.Known() || s.ThemesKnown {
		t.Error("no client means nothing is known")
	}
	f = newFake(rex.SavedTheme{ID: "X", Name: "Unreadable"})
	if _, ok := Read(context.Background(), f).Find(theme.Theme{}); ok {
		t.Error("a theme with unreadable colors must match nothing")
	}
}

func TestConfirmWaits(t *testing.T) {
	dir, f, dark := t.TempDir(), newFake(), made("night", "Night", false)
	r, _ := Plan(dir, Read(context.Background(), f), nil, dark)
	time.AfterFunc(50*time.Millisecond, func() { f.Import(context.Background(), r.Imports[0]) })
	begin := time.Now()
	if res, _ := Confirm(context.Background(), f, r); res.Status != Done || time.Since(begin) > 2*time.Second {
		t.Errorf("%+v after %v", res, time.Since(begin))
	}
}

func TestPendingFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if taken, err := Withdraw(dir); err != nil || !taken || !Taken(dir) {
		t.Errorf("nothing there: %v, %v", taken, err)
	}
	r := Request{BlockID: "block:own", Created: time.Unix(1798560889, 0), Dark: "D", Before: Slots{"a", "b"}}
	for range 2 {
		if err := WritePending(dir, r); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(pendingPath(dir))
	if want := `{"version":1,"block_id":"block:own","created":1798560889,"imports":[],"light":"","dark":"D","scheme":""}`; string(b) != want {
		t.Errorf("got %s", b)
	}
	info, _ := os.Stat(pendingPath(dir))
	left, _ := os.ReadDir(dir)
	if info.Mode().Perm() != 0o600 || len(left) != 1 || Taken(dir) {
		t.Errorf("mode %v, %d files", info.Mode(), len(left))
	}
	if taken, err := Withdraw(dir); err != nil || taken || !Taken(dir) {
		t.Errorf("%v, %v", taken, err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 || left[0].Name() != withdrawn {
		t.Errorf("in the folder: %v", left)
	}
}

// The plugin and HexRex may go for the file at the same moment.
func TestOnlyOneGetsTheOffer(t *testing.T) {
	dir := t.TempDir()
	for range 3000 {
		if err := os.WriteFile(pendingPath(dir), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		plugin := make(chan bool)
		go func() { plugin <- os.Remove(pendingPath(dir)) == nil }() // like lua/hexrex.lua
		taken, err := Withdraw(dir)
		if saved := <-plugin; err != nil || saved != taken {
			t.Fatalf("the plugin saved: %v, HexRex thinks: %v, %v", saved, taken, err)
		}
	}
}

func TestMakeVisible(t *testing.T) {
	dark, light := made("night", "Night", false), made("day-1", "Day", true)
	plan := func(f *rextest.Fake, th *theme.Theme) (string, Request) {
		dir, s := t.TempDir(), Read(context.Background(), f)
		r, err := Plan(dir, s, map[bool]*theme.Theme{true: th}[th.Light], map[bool]*theme.Theme{false: th}[th.Light])
		if err != nil {
			t.Fatal(err)
		}
		r.MakeVisible(s, th.Light)
		return dir, r
	}
	for name, c := range map[string]struct {
		scheme   string
		macLight bool
		th       *theme.Theme
		want     string // the scheme afterward
	}{
		"light theme, dark Mac":         {"", false, light, "light"},
		"dark theme, light Mac":         {"auto", true, dark, "dark"},
		"dark theme, dark Mac":          {"", false, dark, ""},
		"light theme, already light":    {"light", false, light, "light"},
		"dark theme, Rex set to light":  {"light", false, dark, "dark"},
		"light theme, Rex set to light": {"light", true, light, "light"},
	} {
		f := newFake()
		f.Scheme, f.MacLight = c.scheme, c.macLight
		dir, r := plan(f, c.th)
		if res := step(t, dir, f, r, ""); res.Status != Done || f.Scheme != c.want {
			t.Errorf("%s: %+v, scheme %q", name, res, f.Scheme)
		}
	}

	// A failed save puts the scheme back too.
	f := newFake()
	dir, r := plan(f, light)
	res := step(t, dir, f, r, "imports")
	if res.Status != Failed || f.Scheme != "light" {
		t.Fatalf("%+v, scheme %q", res, f.Scheme)
	}
	if back := step(t, dir, f, *r.putBack(), ""); back.Status != Done || f.Scheme != "auto" {
		t.Errorf("%+v, scheme %q", back, f.Scheme)
	}
	// If only the scheme fails, the theme is still saved.
	f = newFake()
	dir, r = plan(f, light)
	if res := step(t, dir, f, r, "scheme"); res.Status != Done || f.Light != "FAKE-1" {
		t.Errorf("%+v", res)
	}
	// If nothing could be read, set it anyway.
	f = newFake()
	f.NoScheme = true
	if _, r = plan(f, dark); r.Scheme != "dark" || r.putBack().Scheme != "" {
		t.Errorf("%+v", r)
	}
	f = newFake()
	_, r = plan(f, light)
	if err := Apply(context.Background(), f, r); err != nil || f.Scheme != "light" {
		t.Errorf("Apply: %v, scheme %q", err, f.Scheme)
	}
}

func TestThemeFiles(t *testing.T) {
	dir := t.TempDir()
	for name, want := range map[string]string{
		"Night": "Night", "A/B: C": "A-B- C", "../../etc/passwd": "-..-etc-passwd", "...": "id", "": "id", "\x1b\x07": "id", ".hidden": "hidden",
		"a\x1b[31m\nb": "a[31m b", " . x": "x",
	} {
		th := *made("id", name, false)
		path, err := writeTheme(dir, th)
		if err != nil || path != filepath.Join(dir, "themes", "id", want) {
			t.Errorf("%q: %q, %v", name, path, err)
			continue
		}
		f, _ := os.Open(path)
		back, err := theme.ParseGhostty(want, f)
		f.Close()
		if err != nil || back.Background != th.Background || back.ANSI != th.ANSI {
			t.Errorf("%q: read back %v", name, err)
		}
	}
	long := FileName(*made("id", strings.Repeat("漢", 500), false))
	if len(long) > maxFileName || strings.Trim(long, "漢") != "" {
		t.Errorf("%d bytes: %q", len(long), long)
	}
	for _, id := range []string{"", ".", "..", "a/b", "../x"} {
		if _, err := writeTheme(dir, *made(id, "x", false)); err == nil {
			t.Errorf("ID %q was accepted", id)
		}
	}
	info, _ := os.Stat(filepath.Join(dir, "themes", "id"))
	if info.Mode().Perm() != 0o700 {
		t.Errorf("folder mode %v", info.Mode())
	}
}

func TestApply(t *testing.T) {
	dir, f, dark := t.TempDir(), newFake(), made("night", "Night", false)
	r, _ := Plan(dir, Read(context.Background(), f), dark, nil)
	if err := Apply(context.Background(), f, r); err != nil {
		t.Fatal(err)
	}
	res, _ := Confirm(context.Background(), f, r)
	if res.Status != NeedsStep {
		t.Fatalf("%+v", res)
	}
	Apply(context.Background(), f, *res.Next)
	if res, _ = Confirm(context.Background(), f, *res.Next); res.Status != Done || f.Light != "FAKE-1" || f.Dark != "old-dark" {
		t.Errorf("%+v", res)
	}
	f.RemoteOff = true
	if err := Apply(context.Background(), f, r); !errors.Is(err, rex.ErrRemoteControlOff) {
		t.Errorf("got %v", err)
	}
	if err := Apply(context.Background(), nil, r); err == nil {
		t.Error("no client should be an error")
	}
}

func TestSmallChangesToOwnThemesAreSaved(t *testing.T) {
	dir, f := t.TempDir(), newFake()
	own := made("mine-0123456789abcdef", "Own", false)
	own.Origin, own.Cursor = "mine", theme.RGB{R: 9}
	for range 2 { // the second time, Rex has it
		r, err := Plan(dir, Read(context.Background(), f), nil, own)
		if err != nil {
			t.Fatal(err)
		}
		if res := step(t, dir, f, r, ""); res.Status != Done {
			t.Fatalf("%+v", res)
		}
	}
	first := f.Dark
	for i, change := range []func(){
		func() { own.Cursor.G++ }, func() { own.CursorText.G++ }, func() { own.SelectionBG.G++ }, func() { own.SelectionFG.G++ },
	} {
		change()
		s := Read(context.Background(), f)
		if _, ok := s.Find(*own); ok || !s.SameName(*own) {
			t.Errorf("change %d wasn't noticed", i)
		}
		r, err := Plan(dir, s, nil, own)
		if err != nil || len(r.Imports) != 1 {
			t.Fatalf("change %d: %+v %v", i, r, err)
		}
		if res := step(t, dir, f, r, ""); res.Status != Done || f.Dark == first || len(f.Themes) != i+2 {
			t.Errorf("change %d: %+v, %d themes", i, res, len(f.Themes))
		}
	}
	// Themes from the collection are still recognized without those colors.
	other := made("id", "Other", false)
	s := State{rex.Settings{Themes: []rex.SavedTheme{inRex("A", other)}, ThemesKnown: true}}
	if id, ok := s.Find(*other); !ok || id != "A" || s.SameName(*other) {
		t.Errorf("%q %v", id, ok)
	}
}

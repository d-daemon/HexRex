package rextest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/theme"
)

func file(t *testing.T, name string, light bool, red uint8) string {
	t.Helper()
	th := theme.Theme{Background: theme.RGB{R: red}, Foreground: theme.RGB{R: 255, G: 255, B: 255}, Extra: map[int]theme.RGB{20: {G: 1}}}
	if light {
		th.Background, th.Foreground = theme.RGB{R: red, G: 255, B: 255}, theme.RGB{}
	}
	path := filepath.Join(t.TempDir(), name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := th.WriteGhostty(f); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestImport(t *testing.T) {
	ctx := context.Background()
	f := &Fake{Light: "L", Dark: "D"}
	night := file(t, "Example Night", false, 10)
	for range 2 {
		if err := f.Import(ctx, night); err != nil {
			t.Fatal(err)
		}
	}
	now := f.Settings(ctx)
	themes, light, dark := now.Themes, now.Light, now.Dark
	if len(themes) != 1 || themes[0].Name != "Example Night" || themes[0].Appearance != "dark" || light != "L" || dark != themes[0].ID || themes[0].Colors.Background.R != 10 {
		t.Fatalf("%+v, light %q, dark %q", themes, light, dark)
	}
	themes[0].Colors.Extra[20] = theme.RGB{}
	if again := f.Settings(ctx).Themes; again[0].Colors.Extra[20].G != 1 {
		t.Error("the result isn't a copy")
	}
	if err := f.Import(ctx, file(t, "Example Day", true, 250)); err != nil {
		t.Fatal(err)
	}
	if err := f.Import(ctx, file(t, "Example Night", false, 11)); err != nil { // recolored
		t.Fatal(err)
	}
	now = f.Settings(ctx)
	light, dark = now.Light, now.Dark
	if len(f.Themes) != 3 || light != f.Themes[1].ID || dark != f.Themes[2].ID {
		t.Errorf("light %q, dark %q, %d themes", light, dark, len(f.Themes))
	}
	if f.Import(ctx, "/no/such/file") == nil {
		t.Error("no error for a missing file")
	}
}

func TestRemoteOffFailuresAndCalls(t *testing.T) {
	ctx := context.Background()
	broken := errors.New("broken")
	f := &Fake{RemoteOff: true, Panes: []rex.Pane{{BlockID: "b"}}, Fail: map[string]error{"Settings": broken}}
	if err := f.SetSlot(ctx, true, "x"); !errors.Is(err, rex.ErrRemoteControlOff) || f.Light != "" {
		t.Errorf("SetSlot: %v", err)
	}
	if err := f.Import(ctx, "/x"); !errors.Is(err, rex.ErrRemoteControlOff) {
		t.Errorf("Import: %v", err)
	}
	if s := f.Settings(ctx); s.Known() || s.ThemesKnown || s.Scheme != "" {
		t.Errorf("Settings: %+v", s)
	}
	f.Update(func(f *Fake) { f.RemoteOff = false })
	if err := f.SetSlot(ctx, false, "y"); err != nil || f.Dark != "y" {
		t.Errorf("SetSlot: %v", err)
	}
	if p, err := f.PanesInWindow(ctx, "s", "w"); err != nil || len(p) != 1 {
		t.Errorf("%v, %v", p, err)
	}
	want := []string{"SetSlot light x", "Import /x", "Settings", "SetSlot dark y", "PanesInWindow s w"}
	if got := f.Calls(); !reflect.DeepEqual(got, want) {
		t.Errorf("calls %q", got)
	}
}

func TestManyAtOnce(t *testing.T) {
	f, path := &Fake{}, file(t, "X", false, 1)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx := context.Background()
			f.Import(ctx, path)
			f.Settings(ctx)
			f.SetSlot(ctx, true, "z")
			f.Calls()
		}()
	}
	wg.Wait()
	if len(f.Themes) != 1 {
		t.Errorf("%d themes", len(f.Themes))
	}
}

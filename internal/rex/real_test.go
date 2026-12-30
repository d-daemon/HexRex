package rex

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/d-daemon/hexrex/internal/theme"
)

// The files in testdata/real came from Rex 1.0.1 on a real Mac. IDs, names and
// other personal details were replaced, but the shape is Rex's own.
func real(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/real/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRealPaneList(t *testing.T) {
	f := newFakes(t)
	raw := real(t, "list_blocks.json")
	f.on(reply{Out: raw}, "rex", "api", "call", "-s", "s1", "session.list_blocks")
	var all struct {
		Blocks []struct{ Block_ID, Window_ID string }
	}
	if err := json.Unmarshal([]byte(raw), &all); err != nil {
		t.Fatal(err)
	}
	perWindow := map[string]int{}
	for i, b := range all.Blocks {
		perWindow[b.Window_ID]++
		f.pane("s1", b.Block_ID, 100+i, "ttys001")
	}
	shared := false
	for _, own := range all.Blocks {
		f.opts.OwnBlock = own.Block_ID
		got, err := f.client().PanesInWindow(bg(t), "s1", "")
		if err != nil || len(got) != perWindow[own.Window_ID]-1 {
			t.Errorf("from %s: %+v, %v", own.Block_ID, got, err)
		}
		for _, p := range got {
			shared = true
			if p.TTY == "" || p.BlockID == own.Block_ID {
				t.Errorf("from %s: %+v", own.Block_ID, p)
			}
		}
	}
	if !shared {
		t.Error("the sample should have two panes in one tab")
	}
}

func TestRealClientList(t *testing.T) {
	f := newFakes(t)
	f.opts.ClientID = ""
	f.on(reply{Out: real(t, "client_ls.json")}, "rex", "client", "ls", "--json")
	if got, err := f.client().(*client).app(bg(t)); err != nil || got != "client:0001" {
		t.Errorf("%q, %v", got, err)
	}
}

func TestRealSettings(t *testing.T) {
	f := newFakes(t)
	f.on(reply{Out: real(t, "prefs.plist")}, "defaults", "export", "com.superlogical.rex", "-")
	light, dark, err := f.client().CurrentThemes(bg(t))
	if err != nil || light != "builtin-theme" || dark != "theme:0001" {
		t.Errorf("%q, %q, %v", light, dark, err)
	}
	got, err := f.client().CustomThemes(bg(t))
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
	for _, x := range got {
		if x.Appearance != "dark" || x.Colors.Name == "" || !x.AllColors || x.Colors.SelectionBG == (theme.RGB{}) {
			t.Errorf("%s: its colors weren't read", x.ID)
		}
	}
	if got[0].Colors.Extra != nil || len(got[1].Colors.Extra) != 240 {
		t.Errorf("extra colors: %d and %d", len(got[0].Colors.Extra), len(got[1].Colors.Extra))
	}
}

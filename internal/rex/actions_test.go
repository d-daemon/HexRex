package rex

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const refusal = "Rex.app is not accepting actions. Turn on Remote Control in its Settings under General."

func TestActionArguments(t *testing.T) {
	f := newFakes(t)
	f.opts.ClientID = "client:1"
	for _, a := range []string{"client.theme.import path=/abs/HexRex Test", "client.setting.themes.light.palette value=ID-1", "client.setting.themes.dark.palette value=ID-2", "client.setting.interface.appearance.scheme value=light"} {
		action, value, _ := strings.Cut(a, " ")
		f.on(reply{}, "rex", "-C", "client:1", "do", action, value)
	}
	c := f.client()
	if s, err := c.RemoteControl(bg(t)); s != Unknown || err != nil {
		t.Errorf("before any call: %v, %v", s, err)
	}
	for _, err := range []error{c.Import(bg(t), "/abs/HexRex Test"), c.SetSlot(bg(t), true, "ID-1"), c.SetSlot(bg(t), false, "ID-2"), c.SetScheme(bg(t), "light")} {
		if err != nil {
			t.Error(err)
		}
	}
	if s, _ := c.RemoteControl(bg(t)); s != On {
		t.Errorf("after a success: %v", s)
	}
	if n := len(f.calls()); n != 4 {
		t.Errorf("%d calls, want 4", n)
	}
	for _, err := range []error{c.Import(bg(t), "relative"), c.Import(bg(t), ""), c.Import(bg(t), "/a\nb"), c.SetSlot(bg(t), true, ""), c.SetScheme(bg(t), ""), c.SetScheme(bg(t), "sepia"), c.SetSlot(bg(t), true, "a\x1bb")} {
		if err == nil {
			t.Error("bad input was accepted")
		}
	}
	if n := len(f.calls()); n != 4 {
		t.Error("bad input reached Rex")
	}
}

func TestActionFailures(t *testing.T) {
	f := newFakes(t)
	f.opts.ClientID = "c"
	args := []string{"-C", "c", "do", "client.theme.import", "path=/x"}
	c := f.client()
	f.on(reply{Code: 1, Err: refusal}, "rex", args...)
	if err := c.Import(bg(t), "/x"); !errors.Is(err, ErrRemoteControlOff) {
		t.Errorf("got %v", err)
	}
	if s, _ := c.RemoteControl(bg(t)); s != Off {
		t.Errorf("after a refusal: %v", s)
	}
	f.on(reply{Code: 1, Err: "that isn't\x1b[2J a theme"}, "rex", args...)
	if err := c.Import(bg(t), "/x"); err == nil || errors.Is(err, ErrRemoteControlOff) || !strings.Contains(err.Error(), "that isn't") || strings.Contains(err.Error(), "\x1b") {
		t.Errorf("got %q", err)
	}
	if s, _ := c.RemoteControl(bg(t)); s != Off {
		t.Errorf("another failure changed the state to %v", s)
	}
}

func TestActionTimeoutIsUnknown(t *testing.T) {
	f := newFakes(t)
	f.opts.ClientID, f.opts.Timeout = "c", 300*time.Millisecond
	f.on(reply{Delay: 3 * time.Second}, "rex", "-C", "c", "do", "client.setting.themes.dark.palette", "value=x")
	c := f.client()
	if err := c.SetSlot(bg(t), false, "x"); err == nil || !strings.Contains(err.Error(), "may have") {
		t.Errorf("got %v", err)
	}
	if n := len(f.calls()); n != 1 {
		t.Errorf("%d calls, want 1", n)
	}
	if s, _ := c.RemoteControl(bg(t)); s != Unknown {
		t.Errorf("state %v", s)
	}
}

func TestPickingTheApp(t *testing.T) {
	app := func(id string) string { return `{"client_id":"` + id + `","info":{"kind":"app","x":1}}` }
	other := `{"client_id":"a"},{"client_id":"b","info":null},{"client_id":"c","info":{"kind":"cli"}}`
	for name, tc := range map[string]struct {
		r    reply
		want string // the client used, or part of the error
	}{
		"one app":  {reply{Out: `{"clients":[` + other + `,` + app("mac") + `]}`}, ""},
		"no app":   {reply{Out: `{"clients":[` + other + `]}`}, "found 0"},
		"two apps": {reply{Out: `{"clients":[` + app("mac") + `,` + app("two") + `]}`}, "found 2"},
		"failed":   {reply{Code: 1, Err: "server is gone"}, "server is gone"},
	} {
		f := newFakes(t)
		f.on(tc.r, "rex", "client", "ls", "--json")
		f.on(reply{}, "rex", "-C", "mac", "do", "client.theme.import", "path=/x")
		err := f.client().Import(bg(t), "/x")
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: %v", name, err)
		}
		if strings.HasPrefix(tc.want, "found") && !errors.Is(err, ErrNoApp) {
			t.Errorf("%s: %v isn't ErrNoApp", name, err)
		}
	}
}

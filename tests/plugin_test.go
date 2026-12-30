// Package tests checks the Lua plugin with a fake rex table.
package tests

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	lua "github.com/yuin/gopher-lua"
)

const own = "block:own"

// host is a fake Rex that records what the plugin asks for.
type host struct {
	t       *testing.T
	L       *lua.LState
	home    string
	state   string
	bin     string
	calls   []string // in order: bind, queue, layer, focus
	actions map[string]*lua.LTable
	layer   *lua.LTable // the last floating pane
	view    string      // JSON
}

const (
	closedView = `{"windows":[{"window_id":"window:1","layers":[{"blocks":[{"block_id":"block:own","label":"zsh"}]}]}]}`
	openView   = `{"windows":[{"window_id":"window:0","layers":[{"blocks":[{"block_id":"block:other"}]}]},{"window_id":"window:1","layers":[{"blocks":[]},{"blocks":[{"block_id":"block:own","label":"hexrex"}]}]}]}`
)

func newHost(t *testing.T) *host {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HEXREX_STATE_DIR", "")
	h := &host{t: t, L: lua.NewState(), home: home, state: filepath.Join(home, ".local/state/hexrex"),
		bin: filepath.Join(home, "hexrex"), actions: map[string]*lua.LTable{}, view: closedView}
	t.Cleanup(h.L.Close)
	os.MkdirAll(filepath.Join(h.state, "themes", "a-theme"), 0o700)
	os.WriteFile(h.themeFile(), []byte("background = #000000\n"), 0o600)
	os.WriteFile(h.bin, []byte("#!/bin/sh\n"), 0o755)

	L := h.L
	fn := func(f func(L *lua.LState) int) *lua.LFunction { return L.NewFunction(f) }
	table := func(m map[string]lua.LValue) *lua.LTable {
		x := L.NewTable()
		for k, v := range m {
			x.RawSetString(k, v)
		}
		return x
	}
	L.SetGlobal("rex", table(map[string]lua.LValue{
		"action": fn(func(L *lua.LState) int {
			a := L.CheckTable(1)
			h.actions[a.RawGetString("name").String()] = a
			return 0
		}),
		"bind": fn(func(L *lua.LState) int {
			h.calls = append(h.calls, "bind "+L.CheckString(1)+" "+L.CheckString(2)+h.json(L.Get(3)))
			return 0
		}),
		"client": table(map[string]lua.LValue{"queue": fn(func(L *lua.LState) int {
			h.calls = append(h.calls, "queue "+L.CheckString(1)+h.json(L.Get(2)))
			return 0
		})}),
		"layout": table(map[string]lua.LValue{"block": fn(func(L *lua.LState) int { L.Push(L.CheckTable(1)); return 1 })}),
		"json": table(map[string]lua.LValue{"decode": fn(func(L *lua.LState) int {
			var v any
			if err := json.Unmarshal([]byte(L.CheckString(1)), &v); err != nil {
				L.Push(lua.LNil)
				L.Push(lua.LString(err.Error()))
				return 2
			}
			L.Push(toLua(L, v))
			return 1
		})}),
		"session": table(map[string]lua.LValue{
			"view": fn(func(L *lua.LState) int {
				if h.view == "" {
					L.Push(lua.LNil)
					L.Push(lua.LString("no view"))
					return 2
				}
				var v any
				if err := json.Unmarshal([]byte(h.view), &v); err != nil {
					t.Fatal(err)
				}
				L.Push(toLua(L, v))
				return 1
			}),
			"focus_block": fn(func(L *lua.LState) int {
				h.calls = append(h.calls, "focus "+L.CheckTable(1).RawGetString("block_id").String())
				L.Push(L.NewTable())
				return 1
			}),
			"new_layer": fn(func(L *lua.LState) int {
				h.layer = L.CheckTable(1)
				h.calls = append(h.calls, "layer "+h.at(h.layer, "layout", "label").String())
				L.Push(L.NewTable())
				return 1
			}),
		}),
	}))
	return h
}

func (h *host) themeFile() string { return filepath.Join(h.state, "themes", "a-theme", "A Theme") }

func toLua(L *lua.LState, v any) lua.LValue {
	switch v := v.(type) {
	case string:
		return lua.LString(v)
	case float64:
		return lua.LNumber(v)
	case bool:
		return lua.LBool(v)
	case []any:
		x := L.NewTable()
		for _, e := range v {
			x.Append(toLua(L, e))
		}
		return x
	case map[string]any:
		x := L.NewTable()
		for k, e := range v {
			x.RawSetString(k, toLua(L, e))
		}
		return x
	}
	return lua.LNil
}

// json writes a flat table as " {...}", or "" for nothing.
func (h *host) json(v lua.LValue) string {
	x, ok := v.(*lua.LTable)
	if !ok {
		return ""
	}
	m := map[string]string{}
	x.ForEach(func(k, v lua.LValue) { m[k.String()] = v.String() })
	b, _ := json.Marshal(m)
	return " " + string(b)
}

func (h *host) at(v lua.LValue, path ...string) lua.LValue {
	for _, p := range path {
		x, ok := v.(*lua.LTable)
		if !ok {
			return lua.LNil
		}
		v = x.RawGetString(p)
	}
	return v
}

func (h *host) setup(opts string) error {
	path, _ := filepath.Abs("../lua/hexrex.lua")
	return h.L.DoString(fmt.Sprintf("dofile(%q).setup(%s)", path, opts))
}

func (h *host) mustSetup() {
	h.t.Helper()
	if err := h.setup(fmt.Sprintf("{ bin = %q }", h.bin)); err != nil {
		h.t.Fatal(err)
	}
	h.calls = nil
}

// run opens HexRex, or presses "enter" or "escape", and returns what the plugin asked for.
func (h *host) run(name, block string, more map[string]string) []string {
	h.t.Helper()
	h.calls = nil
	ctx := h.L.NewTable()
	for k, v := range map[string]string{"session_id": "session:1", "client_id": "client:1", "block_id": block, "origin": "key"} {
		ctx.RawSetString(k, lua.LString(v))
	}
	for k, v := range more {
		ctx.RawSetString(k, lua.LString(v))
	}
	a, args := h.actions["hexrex"], h.L.NewTable()
	if name != "open" {
		args.RawSetString("key", lua.LString(name))
	}
	if err := h.L.CallByParam(lua.P{Fn: a.RawGetString("run"), Protect: true}, ctx, args); err != nil {
		h.t.Fatalf("%s: %v", name, err)
	}
	return h.calls
}

func (h *host) pendingPath() string { return filepath.Join(h.state, "pending.json") }

func (h *host) valid() map[string]any {
	return map[string]any{"version": 1, "block_id": own, "created": time.Now().Unix(),
		"imports": []string{h.themeFile()}, "light": "", "dark": "old-dark", "scheme": ""}
}

func (h *host) write(v any) {
	h.t.Helper()
	b, ok := v.([]byte)
	if !ok {
		b, _ = json.Marshal(v)
	}
	if err := os.WriteFile(h.pendingPath(), b, 0o600); err != nil {
		h.t.Fatal(err)
	}
}

func (h *host) waiting() bool { _, err := os.Stat(h.pendingPath()); return err == nil }

func same(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s: got\n  %s\nwant\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

const (
	passEnter = `queue pane.send_key {"key":"enter"}`
	enterMode = `queue client.mode.enter {"name":"hexrex"}`
	leaveMode = `queue client.mode.exit`
)

func TestSetupBindsOnlyTheMode(t *testing.T) {
	for _, opts := range []string{"", "{}"} {
		h := newHost(t)
		if err := h.setup(opts); err != nil {
			t.Fatal(err)
		}
		same(t, "bindings", h.calls, `bind hexrex/enter hexrex {"key":"enter"}`, `bind hexrex/escape hexrex {"key":"escape"}`)
		if len(h.actions) != 1 || h.actions["hexrex"].RawGetString("title").String() != "HexRex: Browse Themes" {
			t.Errorf("the palette should have one entry: %v", h.actions)
		}
		if h.actions["hexrex"].RawGetString("repeats") != lua.LTrue {
			t.Error("holding Enter must keep working in other panes")
		}
	}
}

func TestOptions(t *testing.T) {
	h := newHost(t)
	if err := h.setup(`{ key = "cmd+shift+t" }`); err != nil {
		t.Fatal(err)
	}
	if len(h.calls) != 3 || h.calls[2] != "bind cmd+shift+t hexrex" {
		t.Errorf("%q", h.calls)
	}
	for _, bad := range []string{`{ key = 1 }`, `{ bin = {} }`, `{ state_dir = true }`, `{ state_dir = "relative/x" }`, `{ bin = "hexrex" }`, `{ state_dir = "" }`, `{ state_dir = "/a/../b" }`, `"x"`} {
		h := newHost(t)
		err := h.setup(bad)
		if err == nil || !strings.Contains(err.Error(), "hexrex: ") {
			t.Errorf("%s: %v", bad, err)
		}
		if len(h.calls)+len(h.actions) != 0 {
			t.Errorf("%s: it was half set up", bad)
		}
	}
}

func TestOpen(t *testing.T) {
	h := newHost(t)
	if err := h.setup(fmt.Sprintf(`{ bin = %q, state_dir = "~//my state//" }`, h.bin)); err != nil {
		t.Fatal(err)
	}
	same(t, "open", h.run("open", own, nil), "layer hexrex", enterMode)
	options := h.at(h.layer, "layout", "options")
	if got := h.at(options, "command").(*lua.LTable); got.Len() != 1 || got.RawGetInt(1).String() != h.bin {
		t.Errorf("command: %v", h.json(got))
	}
	for k, want := range map[string]string{"HEXREX_SESSION": "session:1", "HEXREX_CLIENT": "client:1", "HEXREX_WINDOW": "window:1", "HEXREX_STATE_DIR": h.home + "/my state"} {
		if got := h.at(options, "env", k).String(); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if h.layer.RawGetString("focus") != lua.LTrue || h.at(options, "exit", "quick_exit_threshold_ms").String() != "5000" {
		t.Error("focus or exit option")
	}

	h.view = openView
	same(t, "already open", h.run("open", "block:other", nil), "focus "+own, leaveMode, enterMode)
}

func TestOpenRefuses(t *testing.T) {
	h := newHost(t)
	h.mustSetup()
	same(t, "remote", h.run("open", own, map[string]string{"server": "devbox"}), "layer HexRex Notice")
	command := h.at(h.layer, "layout", "options", "command").(*lua.LTable)
	if last := command.RawGetInt(command.Len()).String(); !strings.Contains(last, "local sessions") {
		t.Errorf("notice: %q", last)
	}
	if h.layer.RawGetString("focus") == lua.LTrue || !strings.HasPrefix(command.RawGetInt(1).String(), "/") {
		t.Error("a notice must not take focus, and needs a full program path")
	}
	os.Remove(h.bin)
	same(t, "missing program", h.run("open", own, nil), "layer HexRex Notice")
}

func TestSave(t *testing.T) {
	h := newHost(t)
	h.mustSetup()
	h.view = openView
	p := h.valid()
	p["light"] = "new-light"
	h.write(p)
	same(t, "from the palette", h.run("open", own, map[string]string{"origin": "palette"}), "focus "+own, leaveMode, enterMode)
	if !h.waiting() {
		t.Error("only Enter may save")
	}
	same(t, "save", h.run("enter", own, nil),
		`queue client.theme.import {"path":"`+h.themeFile()+`"}`,
		`queue client.setting.themes.light.palette {"value":"new-light"}`,
		`queue client.setting.themes.dark.palette {"value":"old-dark"}`)
	if h.waiting() {
		t.Error("pending.json is still there")
	}
	same(t, "held Enter", h.run("enter", own, nil), passEnter)
	for _, scheme := range []string{"light", "dark", "auto"} {
		p := h.valid()
		p["scheme"] = scheme
		h.write(p)
		got := h.run("enter", own, nil)
		same(t, "the appearance goes last", got[len(got)-1:], `queue client.setting.interface.appearance.scheme {"value":"`+scheme+`"}`)
	}
}

func TestEnterWithNothingWaiting(t *testing.T) {
	h := newHost(t)
	h.mustSetup()
	h.view = openView
	same(t, "in HexRex", h.run("enter", own, nil), passEnter)
	same(t, "in another pane", h.run("enter", "block:other", nil), passEnter)
	h.view = "" // can't tell, so change nothing
	same(t, "no view", h.run("enter", own, nil), passEnter)
	h.view = closedView
	same(t, "HexRex is gone", h.run("enter", own, nil), passEnter, leaveMode)
	same(t, "another server", h.run("enter", own, map[string]string{"server": "devbox"}), passEnter, leaveMode)
}

func TestEscape(t *testing.T) {
	const passEsc = `queue pane.send_key {"key":"escape"}`
	for name, c := range map[string]struct {
		view, block, server, back string
		want                      []string
	}{
		// The mode ends first, while the pane still exists.
		"closes HexRex":           {view: openView, block: own, want: []string{leaveMode, passEsc}},
		"only clears a search":    {view: openView, block: own, back: own, want: []string{passEsc}},
		"left by an older HexRex": {view: openView, block: own, back: "block:old", want: []string{leaveMode, passEsc}},
		"in another pane":         {view: openView, block: "block:other", want: []string{passEsc}},
		"HexRex is already gone":  {view: closedView, block: own, want: []string{leaveMode, passEsc}},
		"can't tell":              {view: "", block: own, want: []string{passEsc}},
		"another server":          {view: openView, block: own, server: "devbox", want: []string{leaveMode, passEsc}},
	} {
		h := newHost(t)
		h.mustSetup()
		h.view = c.view
		if c.back != "" {
			os.WriteFile(filepath.Join(h.state, "esc-goes-back"), []byte(c.back), 0o600)
		}
		more := map[string]string{}
		if c.server != "" {
			more["server"] = c.server
		}
		same(t, name, h.run("escape", c.block, more), c.want...)
	}
}

func TestRejectedFiles(t *testing.T) {
	h := newHost(t)
	h.mustSetup()
	h.view = openView
	other := filepath.Join(h.state, "themes-other", "x")
	os.MkdirAll(other, 0o700)
	os.WriteFile(filepath.Join(other, "y"), []byte("x"), 0o600)
	os.WriteFile(filepath.Join(h.state, "x"), []byte("x"), 0o600)
	os.WriteFile(filepath.Join(h.state, "themes", "flat"), []byte("x"), 0o600)
	os.MkdirAll(filepath.Join(h.state, "themes", "a", "b"), 0o700)
	os.WriteFile(filepath.Join(h.state, "themes", "a", "b", "c"), []byte("x"), 0o600)
	themes := h.state + "/themes/"
	set := func(k string, v any) any { p := h.valid(); p[k] = v; return p }
	path := func(p string) any { return set("imports", []string{p}) }
	now := time.Now().Unix()
	for name, v := range map[string]any{
		"version": set("version", 2), "version text": set("version", "1"), "another pane": set("block_id", "block:other"),
		"old": set("created", now-600), "future": set("created", now+60), "created text": set("created", "now"),
		"broken": []byte("{"), "not a table": []byte("1"), "empty": []byte(""),
		"large":            append([]byte(`{"x":"`), append([]byte(strings.Repeat("x", 65536)), `"}`...)...),
		"three imports":    set("imports", []string{h.themeFile(), h.themeFile(), h.themeFile()}),
		"imports text":     set("imports", h.themeFile()),
		"imports by name":  set("imports", map[string]string{"a": h.themeFile()}),
		"no imports field": set("imports", nil),
		"nothing to do":    map[string]any{"version": 1, "block_id": own, "created": now, "imports": []string{}, "light": "", "dark": "", "scheme": ""},
		"id type":          set("dark", 5), "id missing": set("light", nil), "long id": set("dark", strings.Repeat("x", 201)), "control in id": set("dark", "a\nb"),
		"scheme": set("scheme", "sepia"), "scheme missing": set("scheme", nil), "scheme type": set("scheme", 1),
		"outside": path("/etc/hosts"), "dots": path(themes + "../x"), "dot": path(themes + "./flat"), "dots inside": path(themes + "a/.."),
		"sibling": path(other + "/y"), "relative": path("themes/a-theme/A Theme"), "too few": path(themes + "flat"), "too many": path(themes + "a/b/c"),
		"control": path(themes + "a-theme/A\x07"), "missing": path(themes + "a-theme/Missing"), "a folder": path(themes + "a/b"), "long": path(themes + "a/" + strings.Repeat("x", 1100)),
	} {
		h.write(v)
		same(t, name, h.run("enter", own, nil), passEnter)
		if !h.waiting() {
			t.Errorf("%s: the file was deleted", name)
		}
	}
}

func TestFileThatCantBeDeleted(t *testing.T) {
	h := newHost(t)
	h.mustSetup()
	h.view = openView
	h.write(h.valid())
	os.Chmod(h.state, 0o500)
	defer os.Chmod(h.state, 0o700)
	same(t, "read-only folder", h.run("enter", own, nil), passEnter)
}

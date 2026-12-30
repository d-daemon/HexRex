package setup

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/rex/rextest"
	"github.com/d-daemon/hexrex/internal/store"
	"github.com/d-daemon/hexrex/internal/theme"
)

// fakeCLI counts actions the way Rex would: ourActions for a working block, and one
// for every line with rex.action.
type fakeCLI struct {
	server    []string
	version   string
	checkErr  error
	reloadErr error
	noCount   bool
	reloads   int
	checks    int
	onCheck   func(n int)
}

func (f *fakeCLI) ConfigCheck(_ context.Context, path string) (rex.Check, error) {
	f.checks++
	if f.onCheck != nil {
		f.onCheck(f.checks)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return rex.Check{OK: true}, f.checkErr
	}
	c := rex.Check{OK: true, Actions: strings.Count(string(b), "rex.action")}
	if blk, _ := findBlock(b); blk != nil {
		if p, err := os.ReadFile(blk.pluginPath()); err == nil && strings.Contains(string(p), "works") {
			c.Actions += ourActions
		}
		if strings.Contains(string(b[:blk.from]), "return M") {
			c.OK, c.Problems = false, []string{"error init.lua:3: '<eof>' expected"}
		}
	}
	if strings.Contains(string(b), "BROKEN") {
		c.OK, c.Problems = false, append(c.Problems, "error init.lua:1: broken")
	}
	if f.noCount {
		c.Actions = -1
	}
	return c, f.checkErr
}
func (f *fakeCLI) ConfigReload(context.Context) error { f.reloads++; return f.reloadErr }
func (f *fakeCLI) Actions(context.Context) ([]string, error) {
	return f.server, nil
}
func (f *fakeCLI) Version(context.Context) (string, error) { return f.version, nil }

type world struct {
	t    *testing.T
	env  Env
	vars map[string]string
	cli  *fakeCLI
	rex  *rextest.Fake
	out  *bytes.Buffer
	cfg  string
	app  string
}

func newWorld(t *testing.T, config string) *world {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, vars: map[string]string{}, cli: &fakeCLI{version: "1.0.1"}, rex: &rextest.Fake{Light: "L", Dark: "D"}, out: &bytes.Buffer{}}
	w.app = filepath.Join(home, "Apps", "hexrex")
	w.write(filepath.Join(w.app, "hexrex"), "program", 0o755)
	w.write(filepath.Join(w.app, "lua", "hexrex.lua"), "works", 0o644)
	w.cfg = filepath.Join(home, ".config", "rex", "init.lua")
	w.env = Env{Home: home, Getenv: func(k string) string { return w.vars[k] }, Exe: filepath.Join(w.app, "hexrex"), Version: "0.1.0",
		Now: func() time.Time { return time.Date(2026, 12, 30, 15, 4, 5, 0, time.UTC) }, In: strings.NewReader(""), Out: w.out}
	if config != "-" {
		w.write(w.cfg, config, 0o640)
	}
	return w
}

func (w *world) write(path, text string, mode fs.FileMode) {
	w.t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o700)
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		w.t.Fatal(err)
	}
	os.Chmod(path, mode)
}

func (w *world) read(path string) string { b, _ := os.ReadFile(path); return string(b) }

func (w *world) setup(o Options) error { return Setup(context.Background(), w.env, w.cli, o) }
func (w *world) uninstall(o Options) error {
	return Uninstall(context.Background(), w.env, w.cli, w.rex, o)
}

func (w *world) says(text string) {
	w.t.Helper()
	if !strings.Contains(w.out.String(), text) {
		w.t.Errorf("output lacks %q:\n%s", text, w.out)
	}
}

func (w *world) tree() string {
	var b strings.Builder
	filepath.WalkDir(w.env.Home, func(p string, d fs.DirEntry, err error) error {
		info, _ := d.Info()
		b.WriteString(p + " " + info.Mode().String())
		if info.Mode().IsRegular() {
			b.WriteString(" " + w.read(p))
		}
		b.WriteString("\n")
		return nil
	})
	return b.String()
}

var yes = Options{Yes: true}

func TestSetupThenUninstall(t *testing.T) {
	for _, config := range []string{"", "x = 1\n", "x = 1", "x = 1\r\ny = 2\r\n", "x\n\n\n", "\n", "\r\n", "-- é\nrex.action{}\n"} {
		w := newWorld(t, config)
		if err := w.setup(yes); err != nil {
			t.Fatalf("%q: %v", config, err)
		}
		after := w.read(w.cfg)
		if !strings.HasPrefix(after, config) || !strings.Contains(after, startMark) || w.cli.reloads != 1 {
			t.Errorf("%q became %q", config, after)
		}
		w.says("HexRex: Browse Themes")
		tree := w.tree()
		if err := w.setup(yes); err != nil || w.tree() != tree {
			t.Errorf("%q: a second setup changed something (%v)", config, err)
		}
		w.env.Now = func() time.Time { return time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) }
		if err := w.uninstall(yes); err != nil {
			t.Fatalf("%q: %v", config, err)
		}
		info, _ := os.Stat(w.cfg)
		if got := w.read(w.cfg); got != config || info.Mode().Perm() != 0o640 {
			t.Errorf("%q came back as %q, mode %v", config, got, info.Mode())
		}
		if got := w.read(w.cfg + ".hexrex-20261230-150405.bak"); got != config {
			t.Errorf("backup of %q is %q", config, got)
		}
	}
}

func TestNewConfig(t *testing.T) {
	w := newWorld(t, "-")
	if err := w.setup(yes); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(w.cfg)
	folder, _ := os.Stat(filepath.Dir(w.cfg))
	if info.Mode().Perm() != 0o600 || folder.Mode().Perm() != 0o700 || !strings.HasPrefix(w.read(w.cfg), startMark) {
		t.Errorf("%v %v", info.Mode(), folder.Mode())
	}
	w = newWorld(t, "-")
	w.write(filepath.Join(w.app, "lua", "hexrex.lua"), "faulty", 0o644)
	before := w.tree()
	if err := w.setup(yes); err == nil || !strings.Contains(err.Error(), "didn't load") {
		t.Errorf("a plugin that doesn't load: %v", err)
	}
	if w.tree() != before {
		t.Error("something was left behind")
	}
}

func TestSetupRefusesOrRestores(t *testing.T) {
	for name, c := range map[string]struct {
		config string
		change func(*world)
		want   string
	}{
		"already broken":   {"BROKEN\n", nil, "already has errors"},
		"ends with return": {"local M = {}\nreturn M\n", nil, "above it by hand"},
		"plugin broken":    {"x\n", func(w *world) { w.write(filepath.Join(w.app, "lua", "hexrex.lua"), "faulty", 0o644) }, "didn't load"},
		"plugin missing":   {"x\n", func(w *world) { os.Remove(filepath.Join(w.app, "lua", "hexrex.lua")) }, "is missing"},
		"half a block":     {startMark + "\n", nil, "line 1 of init.lua has no end"},
		"only an end":      {"x\n" + endMark + "\n", nil, "line 2, but not its start"},
		"folder read-only": {"x\n", func(w *world) {
			os.Chmod(filepath.Dir(w.cfg), 0o500)
			w.t.Cleanup(func() { os.Chmod(filepath.Dir(w.cfg), 0o700) })
		}, "nothing was changed"},
	} {
		w := newWorld(t, c.config)
		if c.change != nil {
			c.change(w)
		}
		err := w.setup(yes)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
		info, _ := os.Stat(w.cfg)
		if w.read(w.cfg) != c.config || info.Mode().Perm() != 0o640 || w.cli.reloads != 0 {
			t.Errorf("%s: the config changed or was reloaded", name)
		}
	}
	w := newWorld(t, "x\n")
	if err := Setup(context.Background(), w.env, nil, yes); !errors.Is(err, rex.ErrNotFound) || w.read(w.cfg) != "x\n" {
		t.Errorf("no rex: %v", err)
	}
}

func TestQuestions(t *testing.T) {
	for answer, changes := range map[string]bool{"y\n": true, "YES\n": true, "yes": true, "\n": false, "n\n": false, "": false, "yikes\n": false} {
		w := newWorld(t, "x\n")
		w.env.IsTerm, w.env.In = true, strings.NewReader(answer)
		if err := w.setup(Options{}); err != nil || (w.read(w.cfg) != "x\n") != changes {
			t.Errorf("%q: %v, %q", answer, err, w.read(w.cfg))
		}
	}
	w := newWorld(t, "x\n")
	before := w.tree()
	if err := w.setup(Options{}); !errors.Is(err, ErrUsage) || w.tree() != before {
		t.Errorf("no terminal: %v", err)
	}
	if err := w.setup(Options{DryRun: true, Yes: true}); err != nil || w.tree() != before || w.cli.reloads != 0 {
		t.Errorf("dry run: %v", err)
	}
	w.says("Backup: ~/.config/rex/init.lua.hexrex-20261230-150405.bak")
	w.says(`  if ok then pcall(hexrex.setup, { bin = "` + w.app + `/hexrex" }) end`)
	w = newWorld(t, "-")
	before = w.tree()
	if err := w.setup(Options{DryRun: true}); err != nil || w.tree() != before {
		t.Errorf("dry run without a config: %v", err)
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(b []byte) (int, error) { return f(b) }

func TestChangedMeanwhile(t *testing.T) {
	w := newWorld(t, "x\n")
	w.env.IsTerm = true
	w.env.In = readerFunc(func(b []byte) (int, error) { w.write(w.cfg, "y\n", 0o640); return copy(b, "y\n"), nil })
	if err := w.setup(Options{}); !errors.Is(err, errChanged) || w.read(w.cfg) != "y\n" || len(backups(Config{Real: w.cfg})) != 0 {
		t.Errorf("%v, %q", err, w.read(w.cfg))
	}

	// Someone edits between our change and a failed check.
	w = newWorld(t, "x\n")
	w.write(filepath.Join(w.app, "lua", "hexrex.lua"), "faulty", 0o644)
	w.cli.onCheck = func(n int) {
		if n == 2 {
			w.write(w.cfg, "theirs\n", 0o640)
		}
	}
	err := w.setup(yes)
	if err == nil || !strings.Contains(err.Error(), "To restore the backup, run: cp '") || w.read(w.cfg) != "theirs\n" {
		t.Errorf("%v, %q", err, w.read(w.cfg))
	}
}

func TestFailuresAtEachStep(t *testing.T) {
	defer func() { atStep = func(string) error { return nil } }()
	for _, step := range []string{"backup", "write", "check"} {
		atStep = func(s string) error {
			if s == step {
				atStep = func(string) error { return nil }
				return errors.New("no luck")
			}
			return nil
		}
		w := newWorld(t, "x\n")
		if err := w.setup(yes); err == nil || w.read(w.cfg) != "x\n" {
			t.Errorf("%s: %v, %q", step, err, w.read(w.cfg))
		}
		if entries, _ := os.ReadDir(filepath.Dir(w.cfg)); len(entries) > 2 {
			t.Errorf("%s: left %v", step, entries)
		}
	}
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		atStep = func(s string) error {
			if s == "check" {
				syscall.Kill(os.Getpid(), sig)
				time.Sleep(50 * time.Millisecond)
			}
			return nil
		}
		w := newWorld(t, "x\n")
		if err := w.setup(yes); err == nil || !strings.Contains(err.Error(), "signal") || w.read(w.cfg) != "x\n" {
			t.Errorf("%v: %v, %q", sig, err, w.read(w.cfg))
		}
	}
}

func TestReload(t *testing.T) {
	w := newWorld(t, "x\n")
	w.cli.reloadErr = errors.New("no server")
	if err := w.setup(yes); err != nil || !strings.Contains(w.read(w.cfg), startMark) {
		t.Errorf("%v", err)
	}
	w.says("run this in it: rex config reload")
	if err := w.uninstall(yes); err != nil || w.read(w.cfg) != "x\n" {
		t.Errorf("%v", err)
	}
	w = newWorld(t, "x\n")
	w.cli.noCount = true
	if err := w.setup(yes); err != nil {
		t.Error(err)
	}
	w.says("couldn't confirm that the plugin loads")
	w.says("Check REX_CONFIG")
}

func TestLinks(t *testing.T) {
	w := newWorld(t, "-")
	real := filepath.Join(w.env.Home, "dotfiles", "rex.lua")
	w.write(real, "x\n", 0o600)
	os.MkdirAll(filepath.Dir(w.cfg), 0o700)
	middle := filepath.Join(w.env.Home, "middle")
	os.Symlink(real, middle)
	os.Symlink(middle, w.cfg)
	if err := w.setup(yes); err != nil {
		t.Fatal(err)
	}
	if to, _ := os.Readlink(w.cfg); to != middle || !strings.Contains(w.read(real), startMark) {
		t.Errorf("link goes to %q", to)
	}
	w.says("The file that changes is ~/dotfiles/rex.lua")
	if err := w.uninstall(yes); err != nil || w.read(real) != "x\n" {
		t.Errorf("%v", err)
	}
	if to, _ := os.Readlink(w.cfg); to != middle {
		t.Error("the link is gone")
	}
	os.Remove(real)
	if err := w.setup(yes); err == nil || !strings.Contains(err.Error(), "doesn't exist") {
		t.Errorf("a broken link: %v", err)
	}
}

func TestFindConfig(t *testing.T) {
	w := newWorld(t, "-")
	path := func() string {
		c, err := FindConfig(w.env)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimPrefix(c.Path, w.env.Home)
	}
	if p := path(); p != "/.config/rex/init.lua" {
		t.Error(p)
	}
	w.vars["XDG_CONFIG_HOME"] = w.env.Home + "/xdg"
	if p := path(); p != "/xdg/rex/init.lua" {
		t.Error(p)
	}
	w.vars["REX_CONFIG"] = "~/my.lua"
	if p := path(); p != "/my.lua" {
		t.Error(p)
	}
	os.Mkdir(w.env.Home+"/my.lua", 0o700)
	if _, err := FindConfig(w.env); err == nil {
		t.Error("a folder was accepted")
	}
	w.vars["REX_CONFIG"] = "relative.lua"
	if _, err := FindConfig(w.env); err == nil {
		t.Error("a relative path was accepted")
	}
	w = newWorld(t, "x")
	os.Chmod(w.cfg, 0)
	if _, err := FindConfig(w.env); err == nil {
		t.Error("an unreadable file was accepted")
	}
}

func TestBlock(t *testing.T) {
	lines := blockLines(Install{Program: `/a "b"\c/漢`, Plugin: "/d\n/p.lua"})
	text := strings.Join(lines, "\n")
	if !strings.Contains(text, `"/a \"b\"\\c/漢"`) || !strings.Contains(text, `"/d\010/?.lua;"`) {
		t.Error(text)
	}
	for _, c := range [][3]string{
		{"x\n\n", "y\n", "x\ny\n"}, {"x\n", "y\n", "x\ny\n"}, {"x\n", "", "x"}, {"", "y\n", "y\n"}, {"x\n\nz\n\n", "", "x\n\nz\n"},
	} {
		data := []byte(c[0] + text + "\n" + c[1])
		b, err := findBlock(data)
		if err != nil || b == nil {
			t.Fatal(err)
		}
		if got := string(removeBlock(data, b)); got != c[2] {
			t.Errorf("%q + block + %q left %q", c[0], c[1], got)
		}
	}
	for _, bad := range []string{text + "\n" + text, endMark + "\n" + startMark, startMark + "\n" + startMark + "\n" + endMark} {
		if _, err := findBlock([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if b, err := findBlock([]byte("x " + startMark + "\n")); b != nil || err != nil {
		t.Error("a marker must be a whole line")
	}
}

func rexpkgLoader(w *world) {
	b, err := os.ReadFile("testdata/rexpkg-loader.lua")
	if err != nil {
		w.t.Fatal(err)
	}
	w.write(filepath.Join(filepath.Dir(w.cfg), "rexpkg", "init.lua"), string(b), 0o644)
}

func TestAlreadyLoaded(t *testing.T) {
	for name, c := range map[string]struct {
		config string
		rexpkg bool
		server bool
		want   string // "" means setup goes ahead
	}{
		"rexpkg":              {"x\n\n-- Plugins installed with rexpkg: https://github.com/bedirhangull/rexpkg\nrequire(\"rexpkg\")\n", true, false, "rexpkg already loads HexRex"},
		"rexpkg without us":   {"require(\"rexpkg\")\n", false, false, ""},
		"rexpkg not loaded":   {"-- require(\"rexpkg\")\n", true, false, ""},
		"by hand":             {"x\nrequire('plugins.hexrex').setup()\n", false, false, "Line 2 of"},
		"commented out":       {"-- require('plugins.hexrex')\n--[[ hexrex\nhexrex ]] x\n--[==[ ]] hexrex ]==]\n", false, false, ""},
		"after a fake dashes": {"s = '--' require('hexrex')\n", false, false, "Line 1 of"},
		"only in the server":  {"x\n", false, true, "Rex already has HexRex loaded"},
	} {
		w := newWorld(t, c.config)
		if c.rexpkg {
			rexpkgLoader(w)
		}
		if c.server {
			w.cli.server = []string{"hexrex"}
		}
		err := w.setup(yes)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if changed := w.read(w.cfg) != c.config; changed != (c.want == "") {
			t.Errorf("%s: changed is %v", name, changed)
		}
		w.says(c.want)
	}
	w := newWorld(t, "require(\"rexpkg\")\n")
	rexpkgLoader(w)
	if err := w.uninstall(Options{Yes: true, Purge: true}); err != nil || w.read(w.cfg) != "require(\"rexpkg\")\n" {
		t.Error(err)
	}
	w.says("rexpkg remove hexrex")
}

func TestInstallPaths(t *testing.T) {
	for _, prefix := range []string{"/opt/homebrew", "/usr/local"} {
		w := newWorld(t, "x\n")
		root := w.env.Home + prefix
		keg := root + "/Cellar/hexrex/0.1.0"
		w.write(keg+"/bin/hexrex", "p", 0o755)
		w.write(keg+"/share/hexrex/lua/hexrex.lua", "works", 0o644)
		os.MkdirAll(root+"/opt", 0o755)
		os.MkdirAll(root+"/bin", 0o755)
		os.Symlink("../Cellar/hexrex/0.1.0", root+"/opt/hexrex")
		os.Symlink("../Cellar/hexrex/0.1.0/bin/hexrex", root+"/bin/hexrex")
		w.env.Exe = root + "/bin/hexrex"
		if err := w.setup(yes); err != nil {
			t.Fatal(err)
		}
		if got := w.read(w.cfg); strings.Contains(got, "Cellar") || !strings.Contains(got, root+"/opt/hexrex/share/hexrex/lua/?.lua") {
			t.Error(got)
		}
		if err := w.uninstall(yes); err != nil {
			t.Error(err)
		}
		w.says("Last step: brew uninstall hexrex")
	}
	w := newWorld(t, "x\n")
	w.write(w.env.Home+"/Downloads/h/hexrex", "p", 0o755)
	w.write(w.env.Home+"/Downloads/h/lua/hexrex.lua", "works", 0o644)
	w.env.Exe = w.env.Home + "/Downloads/h/hexrex"
	if err := w.setup(yes); err != nil {
		t.Fatal(err)
	}
	w.says("If you move or delete it")
}

func TestUninstallKeepsOtherLines(t *testing.T) {
	w := newWorld(t, "a\n")
	w.setup(yes)
	w.write(w.cfg, "top\n"+w.read(w.cfg)+"below\n", 0o640)
	os.RemoveAll(w.app)
	if err := w.uninstall(yes); err != nil || w.read(w.cfg) != "top\na\nbelow\n" {
		t.Errorf("%v, %q", err, w.read(w.cfg))
	}
	before := w.tree()
	if err := w.uninstall(yes); err != nil || w.tree() != before {
		t.Errorf("a second uninstall: %v", err)
	}
	w.says("isn't in your Rex config")

	// Already broken: removing must still work.
	w = newWorld(t, "a\n")
	w.setup(yes)
	w.write(w.cfg, "BROKEN\n"+w.read(w.cfg), 0o640)
	if err := w.uninstall(yes); err != nil || strings.Contains(w.read(w.cfg), "hexrex") {
		t.Errorf("a broken config: %v", err)
	}

	w = newWorld(t, "a\n")
	w.setup(yes)
	with := w.read(w.cfg)
	n := w.cli.checks
	w.cli.onCheck = func(i int) {
		if i == n+2 {
			w.cli.checkErr = errors.New("rex crashed")
		}
	}
	if err := w.uninstall(yes); err == nil || w.read(w.cfg) != with {
		t.Errorf("%v", err)
	}
	if err := w.uninstall(Options{DryRun: true}); err != nil || w.read(w.cfg) != with {
		t.Errorf("dry run: %v", err)
	}
}

func fillState(w *world) string {
	dir := filepath.Join(w.env.Home, ".local/state/hexrex")
	for _, f := range []string{"state.json", "lock", "themes/a/Night", "downloads/x", "mine/y", "state.json.damaged-20261230-150405", "esc-goes-back", ".state-withdrawn.tmp"} {
		w.write(filepath.Join(dir, f), "{}", 0o600)
	}
	w.write(filepath.Join(dir, "state.json"), `{"version":1}`, 0o600)
	return dir
}

func TestPurge(t *testing.T) {
	w := newWorld(t, "a\n")
	dir := fillState(w)
	w.setup(yes)
	if err := w.uninstall(yes); err != nil || w.read(filepath.Join(dir, "state.json")) == "" {
		t.Errorf("favorites should be kept: %v", err)
	}
	w.says("Your favorites and own themes are kept")
	outside := filepath.Join(w.env.Home, "precious")
	w.write(filepath.Join(outside, "file"), "keep", 0o600)
	os.RemoveAll(filepath.Join(dir, "mine"))
	os.Symlink(outside, filepath.Join(dir, "mine"))
	os.Symlink(outside, filepath.Join(dir, "themes", "link"))
	w.write(filepath.Join(dir, "notes.txt"), "mine", 0o600)
	if err := w.uninstall(Options{Yes: true, Purge: true}); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(dir)
	if len(left) != 1 || left[0].Name() != "notes.txt" || w.read(filepath.Join(outside, "file")) != "keep" {
		t.Errorf("left %v", left)
	}
	w.says("including your favorites")
	os.Remove(filepath.Join(dir, "notes.txt"))
	w.write(filepath.Join(dir, "state.json"), `{"version":1}`, 0o600)
	w.uninstall(Options{Yes: true, Purge: true})
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("an empty state folder should go")
	}

	w = newWorld(t, "a\n")
	dir = fillState(w)
	w.setup(yes)
	st, _ := store.Open(dir)
	unlock, err := st.Lock()
	if err != nil {
		t.Fatal(err)
	}
	before := w.tree()
	if err := w.uninstall(Options{Yes: true, Purge: true}); err == nil || w.tree() != before {
		t.Errorf("HexRex is open: %v", err)
	}
	unlock()
	for _, shared := range []string{"/", w.env.Home} {
		w.vars["HEXREX_STATE_DIR"] = shared
		if err := w.uninstall(Options{Yes: true, Purge: true}); err == nil || w.tree() != before {
			t.Errorf("%s: %v", shared, err)
		}
	}
}

func TestThemesLeftInRex(t *testing.T) {
	w := newWorld(t, "a\n")
	w.setup(yes)
	th := theme.Theme{Name: "Night", Foreground: theme.RGB{R: 200}, Cursor: theme.RGB{G: 9}}
	var b bytes.Buffer
	th.WriteGhostty(&b)
	w.write(filepath.Join(w.env.Home, ".local/state/hexrex/themes/night/Night"), b.String(), 0o600)
	other := th
	other.Background = theme.RGB{B: 99}
	w.rex.Themes = []rex.SavedTheme{{ID: "D", Name: "Night", Colors: th}, {ID: "x", Name: "Night", Colors: other}, {ID: "y", Name: "Not ours", Colors: th}}
	if err := w.uninstall(Options{Yes: true, Purge: true}); err != nil {
		t.Fatal(err)
	}
	w.says("  Night (in use now)\n")
	if strings.Contains(w.out.String(), "Not ours") || strings.Count(w.out.String(), "  Night") != 1 {
		t.Error(w.out)
	}
}

func TestDoctor(t *testing.T) {
	healthy := func(w *world) {
		w.setup(yes)
		w.cli.server = []string{"hexrex"}
	}
	for name, c := range map[string]struct {
		change func(*world)
		ok     bool
		want   string
	}{
		"healthy":         {nil, true, "ok    Plugin: added by hexrex setup"},
		"other program":   {func(w *world) { w.write(w.env.Home+"/bin/hexrex", "p", 0o755); w.vars["PATH"] = w.env.Home + "/bin" }, true, "warn  Another hexrex is on your PATH: ~/bin/hexrex"},
		"other rex":       {func(w *world) { w.cli.version = "1.1.0" }, true, "warn  Rex 1.1.0"},
		"broken config":   {func(w *world) { w.write(w.cfg, "BROKEN\n"+w.read(w.cfg), 0o600) }, false, "fail  Rex config"},
		"no config":       {func(w *world) { os.Remove(w.cfg); w.cli.server = nil }, false, "warn  There's no Rex config"},
		"not loaded":      {func(w *world) { w.write(w.cfg, "x\n", 0o600); w.cli.server = nil }, false, "fail  Rex doesn't load the plugin"},
		"plugin deleted":  {func(w *world) { os.RemoveAll(w.app + "/lua") }, false, "fail  Rex loads HexRex from a file that is missing"},
		"twice, rexpkg":   {func(w *world) { w.write(w.cfg, w.read(w.cfg)+"require(\"rexpkg\")\n", 0o600); rexpkgLoader(w) }, true, "Rex uses the rexpkg copy, because it comes last"},
		"twice, ours":     {func(w *world) { w.write(w.cfg, "require(\"rexpkg\")\n"+w.read(w.cfg), 0o600); rexpkgLoader(w) }, true, "Rex uses the copy from hexrex setup"},
		"server lacks it": {func(w *world) { w.cli.server = nil }, true, "hasn't loaded the plugin yet"},
		"versioned folder": {func(w *world) {
			w.write(w.env.Home+"/Cellar/hexrex/1/bin/hexrex", "p", 0o755)
			w.write(w.cfg, strings.ReplaceAll(w.read(w.cfg), "/Apps/hexrex/hexrex", "/Cellar/hexrex/1/bin/hexrex"), 0o600)
		}, true, "warn  Your config names a versioned"},
		"theme settings": {func(w *world) { w.rex.NoSlots = true }, true, "warn  Rex's theme settings"},
		"leftover":       {func(w *world) { w.write(filepath.Join(fillState(w), "recovery.json"), "{}", 0o600) }, true, "Run: hexrex restore"},
		"open folder":    {func(w *world) { os.Chmod(fillState(w), 0o755) }, true, "warn  Stored files: other people"},
		"locked folder":  {func(w *world) { d := fillState(w); os.Chmod(d, 0o500); w.t.Cleanup(func() { os.Chmod(d, 0o700) }) }, false, "can't be written"},
		"hostile output": {func(w *world) { w.cli.version = "1\x1b]11;red\x07" }, true, "warn  Rex 1]11;red"},
	} {
		w := newWorld(t, "x\n")
		healthy(w)
		w.out.Reset()
		if c.change != nil {
			c.change(w)
		}
		before, reloads := w.tree(), w.cli.reloads
		ok := Doctor(context.Background(), w.env, w.cli, w.rex)
		if ok != c.ok {
			t.Errorf("%s: %v\n%s", name, ok, w.out)
		}
		w.says(c.want)
		if w.tree() != before || w.cli.reloads != reloads {
			t.Errorf("%s: doctor changed something", name)
		}
		if strings.ContainsAny(w.out.String(), "\x1b\x07") || strings.Contains(w.out.String(), w.env.Home) {
			t.Errorf("%s: control codes or the home folder in\n%s", name, w.out)
		}
		if name == "healthy" && (strings.Contains(w.out.String(), "warn") || strings.Contains(w.out.String(), "fail")) {
			t.Errorf("healthy:\n%s", w.out)
		}
		if strings.Contains(w.out.String(), "Remote Control") { // only a save shows whether it's on
			t.Errorf("%s: doctor can't know this\n%s", name, w.out)
		}
	}
	w := newWorld(t, "x\n")
	if ok := Doctor(context.Background(), w.env, nil, nil); ok {
		t.Error("no rex should fail")
	}
	w.says("Stored files: none yet")

	// With HexRex open, a recovery file is normal.
	w = newWorld(t, "x\n")
	healthy(w)
	dir := fillState(w)
	st, _ := store.Open(dir)
	unlock, _ := st.Lock()
	defer unlock()
	w.write(filepath.Join(dir, "recovery.json"), "{}", 0o600)
	Doctor(context.Background(), w.env, w.cli, w.rex)
	w.says("ok    No leftover preview colors")
}

// Rex's app notices an updated plugin only if the config loads it with require.
func TestBlockLoadsWithRequire(t *testing.T) {
	for path, how := range map[string]string{"/a b/lua/hexrex.lua": "require", "/a;b/lua/hexrex.lua": "dofile", "/a?/lua/hexrex.lua": "dofile"} {
		lines := blockLines(Install{Program: "/p", Plugin: path})
		b, err := findBlock(addBlock(nil, lines))
		if err != nil || b.pluginPath() != path || !strings.Contains(strings.Join(lines, "\n"), "pcall("+how+", ") {
			t.Errorf("%s: %v %q", path, err, lines)
		}
	}
	old := &block{lines: []string{`  local ok, hexrex = pcall(dofile, "/x/lua/hexrex.lua")`}}
	if old.pluginPath() != "/x/lua/hexrex.lua" {
		t.Error("a block from an earlier version")
	}
}

func TestSetupAfterAMove(t *testing.T) {
	for name, gone := range map[string]string{"folder": "", "program": "hexrex", "plugin": "lua"} {
		w := newWorld(t, "a\r\nb\r\n")
		w.setup(yes)
		custom := strings.Replace(w.read(w.cfg), `/hexrex" })`, `/hexrex", key = "cmd+shift+t" })`, 1) + "below\r\n"
		w.write(w.cfg, custom, 0o640)
		os.RemoveAll(filepath.Join(w.app, gone))
		next := filepath.Join(w.env.Home, "New", "hexrex")
		w.write(filepath.Join(next, "hexrex"), "program", 0o755)
		w.write(filepath.Join(next, "lua", "hexrex.lua"), "works", 0o644)
		w.env.Exe = filepath.Join(next, "hexrex")
		w.out.Reset()
		if err := w.setup(yes); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, w.out)
		}
		w.says("which is gone")
		if got, want := w.read(w.cfg), strings.ReplaceAll(custom, w.app, next); got != want || w.cli.reloads != 2 {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	w := newWorld(t, "a\n")
	w.setup(yes)
	edited := strings.Replace(w.read(w.cfg), "pcall(require", "pcall(my_loader", 1)
	edited = strings.Replace(edited, w.app+"/hexrex", "/gone/hexrex", 1)
	w.write(w.cfg, edited, 0o640)
	if err := w.setup(yes); err == nil || !strings.Contains(err.Error(), "edited by hand") || w.read(w.cfg) != edited {
		t.Errorf("lines edited by hand: %v", err)
	}
}

func TestSetupNamesTheOtherCopy(t *testing.T) {
	w := newWorld(t, "a\n")
	w.setup(yes)
	w.says("Added.")
	next := filepath.Join(w.env.Home, "New")
	w.write(filepath.Join(next, "hexrex"), "program", 0o755)
	w.write(filepath.Join(next, "lua", "hexrex.lua"), "works", 0o644)
	w.env.Exe = filepath.Join(next, "hexrex")
	if err := w.setup(yes); err != nil {
		t.Error(err)
	}
	w.says("Rex uses the copy at ~/Apps/hexrex/hexrex.")
}

func TestPurgeWithADamagedFile(t *testing.T) {
	w := newWorld(t, "a\n")
	w.setup(yes)
	dir := fillState(w)
	w.write(filepath.Join(dir, "state.json"), "{", 0o600)
	if err := w.uninstall(Options{Yes: true, Purge: true}); err != nil {
		t.Error(err)
	}
	if left, err := os.ReadDir(dir); !os.IsNotExist(err) {
		t.Errorf("left %v", left)
	}
}

func TestHalfABackupIsRemoved(t *testing.T) {
	w := newWorld(t, "a\n")
	t.Cleanup(func() { atStep = func(string) error { return nil } })
	atStep = func(step string) error {
		if step == "backup written" {
			return errors.New("disk full")
		}
		return nil
	}
	if err := w.setup(yes); err == nil || w.read(w.cfg) != "a\n" || len(backups(Config{Real: w.cfg})) != 0 {
		t.Errorf("%v, backups %v", err, backups(Config{Real: w.cfg}))
	}
}

func TestOnlyLoadingCounts(t *testing.T) {
	for config, loads := range map[string]bool{
		`folders = { "~/src/hexrex" }`: false, `hexrex_dir = 1`: false, `title = "hexrex"`: false,
		`pcall(require, "hexrex")`: true, `dofile(home .. "/hexrex/lua/hexrex.lua")`: true, `local p = "/x/hexrex.lua"`: true, `hexrex.setup{}`: true,
	} {
		l, err := findLoaded(context.Background(), Config{Data: []byte(config)}, nil)
		if err != nil || (l.Line > 0) != loads {
			t.Errorf("%s: %+v %v", config, l, err)
		}
	}
}

func TestStateDirs(t *testing.T) {
	w := newWorld(t, "x\n")
	dirs := func() string {
		d, err := StateDirs(w.env)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(strings.Join(d, " "), w.env.Home, "~")
	}
	const usual = "~/.local/state/hexrex"
	if got := dirs(); got != usual {
		t.Error(got)
	}
	w.setup(yes)
	w.write(w.cfg, strings.Replace(w.read(w.cfg), `/hexrex" })`, `/hexrex", state_dir = "~/own/" })`, 1)+"-- hexrex.setup{ state_dir = '/no' }\nother.setup{ state_dir = '/no' }\n", 0o640)
	w.vars["XDG_STATE_HOME"] = w.env.Home + "/xdg"
	if got := dirs(); got != "~/xdg/hexrex ~/own "+usual {
		t.Error(got)
	}

	own := filepath.Join(w.env.Home, "own")
	w.write(filepath.Join(own, "recovery.json"), `{"version":1,"panes":[]}`, 0o600)
	w.cli.server = []string{"hexrex"}
	w.out.Reset()
	Doctor(context.Background(), w.env, w.cli, w.rex)
	w.says("Run: hexrex restore")
	w.says("Stored files: ~/own")
	w.write(filepath.Join(own, "state.json"), `{"version":1}`, 0o600)
	if err := w.uninstall(Options{Yes: true, Purge: true}); err != nil {
		t.Fatal(err)
	}
	w.says("HEXREX_STATE_DIR='" + own + "' hexrex uninstall --purge")
	if w.read(filepath.Join(own, "state.json")) == "" {
		t.Error("another folder was purged without asking")
	}
	w.vars["HEXREX_STATE_DIR"] = own
	if got := dirs(); got != "~/own" {
		t.Error(got)
	}
}

// The plugin accepts ~ in bin, so a block with it isn't broken.
func TestHomeShortcutInTheBlock(t *testing.T) {
	w := newWorld(t, "a\n")
	w.setup(yes)
	w.write(w.cfg, strings.Replace(w.read(w.cfg), `bin = "`+w.env.Home, `bin = "~`, 1), 0o640)
	before := w.read(w.cfg)
	w.out.Reset()
	if err := w.setup(yes); err != nil || w.read(w.cfg) != before {
		t.Errorf("setup changed it: %v\n%s", err, w.out)
	}
	if strings.Contains(w.out.String(), "Rex uses the copy at") {
		t.Errorf("it's the same copy:\n%s", w.out)
	}
	w.cli.server = []string{"hexrex"}
	if !Doctor(context.Background(), w.env, w.cli, w.rex) {
		t.Errorf("doctor:\n%s", w.out)
	}
}

func TestUninstallNamesEveryKeptFolder(t *testing.T) {
	w := newWorld(t, "a\n")
	w.setup(yes)
	w.write(w.cfg, strings.Replace(w.read(w.cfg), `/hexrex" })`, `/hexrex", state_dir = "~/own" })`, 1), 0o640)
	w.write(filepath.Join(w.env.Home, "own", "state.json"), `{"version":1}`, 0o600)
	if err := w.uninstall(yes); err != nil {
		t.Fatal(err)
	}
	w.says("are kept in ~/own.")
}

func TestUninstallGivesBackEveryByte(t *testing.T) {
	lines := blockLines(Install{Program: "/a/hexrex", Plugin: "/a/lua/hexrex.lua"})
	for _, old := range []string{"", "a", "a\n", "a\n\n", "a\r\nb", "a\r\nb\r\n", "a\r", "\r", "a\nb\r"} {
		data := addBlock([]byte(old), lines)
		b, err := findBlock(data)
		if err != nil {
			t.Fatal(err)
		}
		if got := string(removeBlock(data, b)); got != old {
			t.Errorf("%q came back as %q", old, got)
		}
	}
}

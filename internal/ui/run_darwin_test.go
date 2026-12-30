package ui

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/creack/pty"

	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/mine"
	"github.com/d-daemon/hexrex/internal/preview"
	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/store"
	"github.com/d-daemon/hexrex/internal/theme"
)

// console is a real pseudo-terminal, 100 by 30.
type console struct {
	master, slave *os.File
	mu            sync.Mutex
	got           []byte
}

func newConsole(t *testing.T) *console {
	t.Helper()
	m, s, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	pty.Setsize(m, &pty.Winsize{Cols: 100, Rows: 30})
	c := &console{master: m, slave: s}
	go func() {
		buf := make([]byte, 1<<16)
		for {
			n, err := m.Read(buf)
			c.mu.Lock()
			c.got = append(c.got, buf[:n]...)
			c.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	// The other end stays open: after SIGHUP, Run returns while Bubble Tea is
	// still using it.
	t.Cleanup(func() { m.Close() })
	return c
}

func (c *console) output() []byte { c.mu.Lock(); defer c.mu.Unlock(); return bytes.Clone(c.got) }

func (c *console) typeKeys(s string) { c.master.WriteString(s) }

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out: %s", what)
}

// running is a screen on a console, with a fake preview unless told otherwise.
type running struct {
	*console
	fake *fakePreview
	st   *store.Store
	m    *model
	done chan error
}

func runOn(t *testing.T, c *console, change func(*Deps, *Terminal)) *running {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &running{console: c, fake: &fakePreview{}, st: st, done: make(chan error, 1)}
	term := NewTerminal(c.slave)
	d := Deps{Catalog: catalog.New(catalog.File{Themes: testThemes()}), Store: st, Preview: r.fake, Output: term, Input: c.slave}
	if change != nil {
		change(&d, term)
	}
	r.m = newModel(d, &gate{p: d.Preview})
	return r
}

func (r *running) start(t *testing.T) {
	t.Helper()
	go func() { r.done <- runModel(context.Background(), r.m) }()
	waitUntil(t, "the screen is drawn", func() bool { return bytes.Contains(r.output(), []byte("Aurora Night")) })
}

func (r *running) wait(t *testing.T) error {
	t.Helper()
	select {
	case err := <-r.done:
		return err
	case <-time.After(4 * time.Second):
		t.Fatal("it didn't stop")
		return nil
	}
}

func TestEveryWayOutRestores(t *testing.T) {
	for name, leave := range map[string]func(*running){
		"Esc":     func(r *running) { r.typeKeys("\x1b") },
		"Ctrl-C":  func(r *running) { r.typeKeys("\x03") },
		"SIGTERM": func(*running) { syscall.Kill(os.Getpid(), syscall.SIGTERM) },
		"SIGINT":  func(*running) { syscall.Kill(os.Getpid(), syscall.SIGINT) },
		"SIGHUP":  func(*running) { syscall.Kill(os.Getpid(), syscall.SIGHUP) },
	} {
		r := runOn(t, newConsole(t), nil)
		r.start(t)
		r.typeKeys("j")
		waitUntil(t, "a preview", func() bool { return r.fake.calls() != "" })
		begin := time.Now()
		leave(r)
		if err := r.wait(t); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if name == "SIGHUP" && time.Since(begin) > 400*time.Millisecond {
			t.Errorf("SIGHUP took %v", time.Since(begin))
		}
		if calls := r.fake.calls(); !strings.HasPrefix(calls, "show cinder, restore") || strings.Count(calls, "show") != 1 {
			t.Errorf("%s: %q", name, calls)
		}
		if r.fake.ctxErr != nil {
			t.Errorf("%s: Restore got a context that was already over", name)
		}
	}
}

func TestLastTabIsSavedAfterTheRestore(t *testing.T) {
	r := runOn(t, newConsole(t), nil)
	r.start(t)
	r.typeKeys("\t")
	waitUntil(t, "a preview", func() bool { return r.fake.calls() != "" })
	hold := make(chan struct{})
	r.fake.mu.Lock()
	r.fake.hold = hold
	r.fake.mu.Unlock()
	r.typeKeys("\x03")
	time.Sleep(50 * time.Millisecond)
	if r.st.LastTab() != "" {
		t.Error("the tab was saved before the restore")
	}
	close(hold)
	if err := r.wait(t); err != nil || r.st.LastTab() != "popular-light" {
		t.Errorf("%v, last tab %q", err, r.st.LastTab())
	}
}

func TestPanicRestores(t *testing.T) {
	r := runOn(t, newConsole(t), nil)
	var armed atomic.Bool
	r.m.tabs[1].Themes = func(string) []theme.Theme {
		if armed.Load() {
			panic("on purpose")
		}
		return nil
	}
	r.start(t)
	armed.Store(true)
	stderr := os.Stderr // Bubble Tea prints the panic there
	os.Stderr, _ = os.Open(os.DevNull)
	defer func() { os.Stderr = stderr }()
	r.typeKeys("\t")
	if err := r.wait(t); !errors.Is(err, tea.ErrProgramPanic) || !strings.HasSuffix(r.fake.calls(), "restore") {
		t.Errorf("%v, calls %q", err, r.fake.calls())
	}
}

func TestFailedRestoreIsReported(t *testing.T) {
	r := runOn(t, newConsole(t), nil)
	r.fake.err = errors.New("1 pane still shows preview colors")
	r.start(t)
	r.typeKeys("\x03")
	if err := r.wait(t); err == nil || !strings.Contains(err.Error(), "1 pane still") {
		t.Errorf("got %v", err)
	}
}

var (
	paintStart = []byte("\x1b]10;#")
	paintEnd   = regexp.MustCompile(`\x1b\]4;255;#[0-9a-f]{6}\x1b\\`)
	resetAll   = []byte("\x1b]104\x1b\\\x1b]110\x1b\\\x1b]111\x1b\\\x1b]112\x1b\\\x1b]117\x1b\\\x1b]119\x1b\\")
	oneCode    = regexp.MustCompile(`^\x1b\][0-9;]+#[0-9a-f]{6}\x1b\\`)
)

// TestRealPreview runs the real program with a real preview session. It also
// answers an open question: whether Bubble Tea's drawing and the color codes
// can mix on one terminal.
func TestRealPreview(t *testing.T) {
	other := newConsole(t)
	cat := exec.Command("/bin/cat")
	cat.Stdin, cat.Stdout = other.slave, other.slave
	cat.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cat.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cat.Process.Kill(); cat.Wait() }()
	pane := rex.Pane{BlockID: "block:x", TTY: other.slave.Name(), ChildPID: cat.Process.Pid}

	path := filepath.Join(t.TempDir(), "recovery.json")
	r := runOn(t, newConsole(t), func(d *Deps, term *Terminal) {
		d.Preview = preview.New([]rex.Pane{pane}, term, path)
		d.Store.SetLastTab("all")
	})
	r.start(t)
	for i := range 20 { // down 10, then up 10
		r.typeKeys(map[bool]string{true: "j", false: "k"}[i < 10])
		time.Sleep(12 * time.Millisecond)
	}
	waitUntil(t, "the other pane is painted", func() bool { return paintEnd.Match(other.output()) })
	time.Sleep(80 * time.Millisecond)
	if n := bytes.Count(other.output(), paintStart); n != 1 {
		t.Errorf("the other pane was painted %d times, want 1", n)
	}
	last := r.m.deps.Catalog.All()[0]
	if !bytes.Contains(other.output(), []byte("\x1b]11;"+last.Background.Hex())) {
		t.Error("the other pane doesn't show the last theme")
	}
	r.typeKeys("\x1b")
	if err := r.wait(t); err != nil {
		t.Error(err)
	}
	waitUntil(t, "both are reset", func() bool { return bytes.Contains(r.output(), resetAll) && bytes.HasSuffix(other.output(), resetAll) })
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the recovery file is still there")
	}

	out := r.output()
	paints := 0
	for rest := out; ; paints++ {
		i := bytes.Index(rest, paintStart)
		if i < 0 {
			break
		}
		rest = rest[i:]
		for n := range 261 { // 5 main colors and 256 palette colors, with nothing in between
			code := oneCode.Find(rest)
			if code == nil {
				t.Fatalf("paint %d is broken after %d codes: %q", paints, n, rest[:min(60, len(rest))])
			}
			rest = rest[len(code):]
		}
	}
	if paints != 20 {
		t.Errorf("own pane was painted %d times, want 20", paints)
	}
	// Bubble Tea saw a real terminal and its size.
	if !bytes.Contains(out, []byte("┌")) || !bytes.Contains(out, []byte("\x1b[48;2;")) {
		t.Error("no wide layout or no 24-bit colors")
	}
}

func TestQuittingKeepsTheDraft(t *testing.T) {
	for name, leave := range map[string]func(*running){
		"Ctrl-C":  func(r *running) { r.typeKeys("\x03") },
		"SIGTERM": func(*running) { syscall.Kill(os.Getpid(), syscall.SIGTERM) },
		"SIGHUP":  func(*running) { syscall.Kill(os.Getpid(), syscall.SIGHUP) },
	} {
		r := runOn(t, newConsole(t), func(d *Deps, _ *Terminal) { d.Mine, _ = mine.Open(d.Store.Dir()) })
		r.start(t)
		r.typeKeys("e")
		waitUntil(t, "the editor", func() bool { return strings.Contains(string(r.output()), "auto-fill off") })
		r.fake.mu.Lock()
		hold := make(chan struct{})
		r.fake.hold = hold
		r.fake.mu.Unlock()
		r.typeKeys("]")
		waitUntil(t, "a change", func() bool { return strings.Count(r.fake.calls(), "show") == 2 })
		leave(r)
		waitUntil(t, "restoring", func() bool { r.fake.mu.Lock(); defer r.fake.mu.Unlock(); return r.m.gate.closed.Load() })
		if l, _ := mine.Open(r.st.Dir()); len(l.List()) != 0 {
			t.Errorf("%s: the draft was written before the colors were back", name)
		}
		close(hold)
		if err := r.wait(t); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if l, _ := mine.Open(r.st.Dir()); len(l.List()) != 1 || !l.List()[0].Draft {
			t.Errorf("%s: %+v", name, l.List())
		}
	}
}

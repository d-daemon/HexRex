package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"

	"github.com/d-daemon/hexrex/internal/store"
)

func TestMain(m *testing.M) {
	if os.Getenv("HEXREX_TEST_PROGRAM") != "" {
		os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

const resetCodes = "\x1b]104\x1b\\\x1b]110\x1b\\\x1b]111\x1b\\\x1b]112\x1b\\\x1b]117\x1b\\\x1b]119\x1b\\"

type screen struct {
	t      *testing.T
	cmd    *exec.Cmd
	master *os.File
	tty    string
	mu     sync.Mutex
	got    []byte
	exited chan struct{}
}

func startOn(t *testing.T, cmd *exec.Cmd) *screen {
	t.Helper()
	m, s, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	pty.Setsize(m, &pty.Winsize{Cols: 100, Rows: 30})
	x := &screen{t: t, cmd: cmd, master: m, tty: s.Name(), exited: make(chan struct{})}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s, s, s
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		buf := make([]byte, 1<<16)
		for {
			n, err := m.Read(buf)
			x.mu.Lock()
			x.got = append(x.got, buf[:n]...)
			x.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	go func() { cmd.Wait(); close(x.exited) }()
	t.Cleanup(func() { cmd.Process.Kill(); <-x.exited; s.Close(); m.Close() })
	return x
}

func (x *screen) output() string { x.mu.Lock(); defer x.mu.Unlock(); return string(x.got) }

func (x *screen) waitFor(text string) {
	x.t.Helper()
	for end := time.Now().Add(6 * time.Second); time.Now().Before(end); time.Sleep(3 * time.Millisecond) {
		if strings.Contains(x.output(), text) {
			return
		}
	}
	x.t.Fatalf("never saw %q in %q", text, x.output())
}

func (x *screen) exit() int {
	x.t.Helper()
	select {
	case <-x.exited:
		return x.cmd.ProcessState.ExitCode()
	case <-time.After(6 * time.Second):
		x.t.Fatal("it didn't exit")
		return -1
	}
}

type sandbox struct {
	t     *testing.T
	state string
	env   []string
}

func newSandbox(t *testing.T, script string) sandbox {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	os.MkdirAll(bin, 0o755)
	if err := os.WriteFile(filepath.Join(bin, "rex"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, "state")
	return sandbox{t, state, []string{
		"HOME=" + dir, "PATH=/usr/bin:/bin", "TERM=xterm-256color", "REX_BIN_DIR=" + bin, "HEXREX_STATE_DIR=" + state,
		"HEXREX_SESSION=s", "HEXREX_WINDOW=w", "REX_BLOCK=block:own", "HEXREX_TEST_PROGRAM=1", "GORACE=atexit_sleep_ms=0",
	}}
}

func (s sandbox) command(args ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = s.env
	return cmd
}

func (s sandbox) hold() (release func()) {
	s.t.Helper()
	st, err := store.Open(s.state)
	if err != nil {
		s.t.Fatal(err)
	}
	unlock, err := st.Lock()
	if err != nil {
		s.t.Fatal(err)
	}
	return unlock
}

func TestBrowseNeedsATerminal(t *testing.T) {
	code, out, errOut := runCmd()
	if code != 1 || out != "" || !strings.Contains(errOut, "needs a terminal") {
		t.Errorf("%d, %q, %q", code, out, errOut)
	}
}

func TestAlreadyOpen(t *testing.T) {
	s := newSandbox(t, "echo called >> \"$HOME/rex-calls\"; exit 1\n")
	os.MkdirAll(s.state, 0o700)
	leftover := filepath.Join(s.state, "recovery.json")
	os.WriteFile(leftover, []byte(`{"version":1,"panes":[]}`), 0o600)
	defer s.hold()()
	for _, args := range [][]string{nil, {"restore"}} {
		x := startOn(t, s.command(args...))
		if code := x.exit(); code != 1 {
			t.Errorf("%v: exit code %d", args, code)
		}
		x.waitFor("HexRex is already open.")
		if strings.Contains(x.output(), "\x1b]") {
			t.Errorf("%v: it changed colors: %q", args, x.output())
		}
	}
	if _, err := os.Stat(leftover); err != nil {
		t.Error("it ran the recovery")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(s.state), "rex-calls")); err == nil {
		t.Error("it called rex")
	}
}

func TestBrowseWithoutPanes(t *testing.T) {
	s := newSandbox(t, "echo 'no such session' >&2; exit 1\n")
	x := startOn(t, s.command())
	x.waitFor("Previewing in this pane only")
	x.waitFor("Catppuccin Mocha")
	x.master.WriteString("j")
	x.waitFor("\x1b]4;255;")
	x.master.WriteString("\x1b")
	if code := x.exit(); code != 0 {
		t.Errorf("exit code %d", code)
	}
	x.waitFor(resetCodes)
}

func paneAndRex(t *testing.T) (*screen, sandbox) {
	other := startOn(t, exec.Command("/bin/cat"))
	return other, newSandbox(t, fmt.Sprintf(`case "$*" in
*list_blocks*) echo '{"blocks":[{"block_id":"block:x","window_id":"w","creator_name":"com.superlogical.terminal","placement":"placed"}]}';;
*terminal.process*) echo '{"child":{"pid":%d}}';;
*) exit 1;;
esac
`, other.cmd.Process.Pid))
}

func TestBrowsePaintsAndRestores(t *testing.T) {
	other, s := paneAndRex(t)
	x := startOn(t, s.command())
	x.waitFor("Catppuccin Mocha")
	x.master.WriteString("j")
	other.waitFor("\x1b]4;255;")
	x.master.WriteString("\x1b")
	if code := x.exit(); code != 0 {
		t.Errorf("exit code %d", code)
	}
	if !strings.HasSuffix(other.output(), resetCodes) || strings.Contains(x.output(), "Previewing in this pane only") {
		t.Errorf("the other pane ends with %q", other.output()[max(0, len(other.output())-60):])
	}
}

func TestRestoreAfterAKill(t *testing.T) {
	other, s := paneAndRex(t)
	x := startOn(t, s.command())
	x.waitFor("Catppuccin Mocha")
	x.master.WriteString("j")
	other.waitFor("\x1b]4;255;")
	time.Sleep(50 * time.Millisecond)
	x.cmd.Process.Kill()
	x.exit()
	file := filepath.Join(s.state, "recovery.json")
	b, err := os.ReadFile(file)
	if err != nil || !json.Valid(b) || !bytes.Contains(b, []byte(other.tty)) {
		t.Fatalf("recovery file: %v, %s", err, b)
	}
	for i := range 2 { // the second time there's nothing left to do
		y := startOn(t, s.command("restore"))
		if code := y.exit(); code != 0 {
			t.Errorf("run %d: exit code %d, %q", i, code, y.output())
		}
		y.waitFor(resetCodes)
	}
	other.waitFor(resetCodes)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("the recovery file is still there")
	}
}

func TestRestoreReportsADamagedFile(t *testing.T) {
	s := newSandbox(t, "exit 1\n")
	os.MkdirAll(s.state, 0o700)
	os.WriteFile(filepath.Join(s.state, "recovery.json"), []byte("{"), 0o600)
	x := startOn(t, s.command("restore"))
	if code := x.exit(); code != 1 {
		t.Errorf("exit code %d", code)
	}
	x.waitFor("damaged")
	if cmd := s.command("restore", "extra"); cmd.Run() == nil || cmd.ProcessState.ExitCode() != 2 {
		t.Error("an extra argument should be wrong usage")
	}
}

func TestDamagedFavoritesAreMentioned(t *testing.T) {
	s := newSandbox(t, "exit 1\n")
	os.MkdirAll(s.state, 0o700)
	os.WriteFile(filepath.Join(s.state, "state.json"), []byte("{"), 0o600)
	x := startOn(t, s.command())
	x.waitFor("Your saved favorites were damaged")
	x.master.WriteString("\x03")
	if code := x.exit(); code != 0 {
		t.Errorf("exit code %d", code)
	}
}

// These tests never press Enter: the save menu reads Rex's settings through
// macOS, which would return the real ones whatever HOME says.
func TestLeftoverChoiceIsRemoved(t *testing.T) {
	s := newSandbox(t, "exit 1\n")
	os.MkdirAll(s.state, 0o700)
	file := filepath.Join(s.state, "pending.json")
	os.WriteFile(file, []byte("{}"), 0o600)
	x := startOn(t, s.command())
	x.waitFor("Catppuccin Mocha")
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("an old choice could still be saved")
	}
	x.master.WriteString("\x1b")
	x.exit()
}

func TestDraftSurvivesAKill(t *testing.T) {
	pane, s := paneAndRex(t)
	x := startOn(t, s.command())
	x.waitFor("Popular")
	x.master.WriteString("e")
	x.waitFor("auto-fill off")
	x.master.WriteString("#")
	x.waitFor("Six digits")
	x.master.WriteString("123456\r")
	pane.waitFor("\x1b]11;#123456")
	drafts := filepath.Join(s.state, "mine", "drafts", "*.json")
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if found, _ := filepath.Glob(drafts); len(found) == 1 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("no draft was written")
		}
	}
	x.cmd.Process.Kill()
	<-x.exited

	x = startOn(t, s.command())
	x.waitFor("Mine")
	x.master.WriteString("n")
	x.waitFor("Pick a few colors")
	x.master.WriteString("\r")
	x.waitFor("\x1b]11;#123456")
	x.master.WriteString("\x03")
	if code := x.exit(); code != 0 {
		t.Errorf("exit code %d", code)
	}
	if !strings.Contains(pane.output(), resetCodes) {
		t.Error("the pane wasn't reset")
	}
}

// The plugin may use another folder than a shell would.
func TestRestoreLooksInEveryFolder(t *testing.T) {
	other, s := paneAndRex(t)
	home := filepath.Dir(s.state)
	usual := filepath.Join(home, ".local", "state", "hexrex")
	x := startOn(t, s.command())
	x.waitFor("Catppuccin Mocha")
	x.master.WriteString("j")
	other.waitFor("\x1b]4;255;")
	time.Sleep(50 * time.Millisecond)
	x.cmd.Process.Kill()
	x.exit()
	os.MkdirAll(filepath.Dir(usual), 0o700)
	if err := os.Rename(s.state, usual); err != nil {
		t.Fatal(err)
	}
	for i, e := range s.env {
		if strings.HasPrefix(e, "HEXREX_STATE_DIR=") {
			s.env[i] = "XDG_STATE_HOME=" + filepath.Join(home, "xdg")
		}
	}
	y := startOn(t, s.command("restore"))
	if code := y.exit(); code != 0 {
		t.Errorf("exit code %d, %q", code, y.output())
	}
	other.waitFor(resetCodes)
	y.waitFor("back to your Rex theme")
	z := startOn(t, s.command("restore"))
	z.exit()
	z.waitFor(usual)
	if strings.Contains(z.output(), "back to your Rex theme") {
		t.Error("it claims to have restored something")
	}
}

func TestFilesOfANewerVersion(t *testing.T) {
	s := newSandbox(t, "exit 1\n")
	file := filepath.Join(s.state, "state.json")
	os.MkdirAll(s.state, 0o700)
	os.WriteFile(file, []byte(`{"version":2}`), 0o600)
	x := startOn(t, s.command())
	x.waitFor("A newer HexRex saved your favorites")
	x.master.WriteString("\x1b[C") // another list, which HexRex would remember
	x.waitFor("Catppuccin Latte")
	x.master.WriteString("\x1b")
	if code := x.exit(); code != 0 {
		t.Errorf("exit code %d", code)
	}
	if b, _ := os.ReadFile(file); string(b) != `{"version":2}` {
		t.Errorf("the file is now %s", b)
	}
}

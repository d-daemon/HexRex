package preview

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/d-daemon/hexrex/internal/rex"
)

type screen struct {
	t      *testing.T
	pane   rex.Pane
	cmd    *exec.Cmd
	master *os.File

	paused atomic.Bool
	delay  atomic.Int64
	size   atomic.Int64

	mu  sync.Mutex
	got []byte
}

func newScreen(t *testing.T) *screen {
	t.Helper()
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	s := &screen{t: t, master: master, cmd: exec.Command("/bin/cat")}
	s.size.Store(1 << 16)
	s.cmd.Stdin, s.cmd.Stdout, s.cmd.Stderr = slave, slave, slave
	s.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := s.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	s.pane = rex.Pane{BlockID: "block:" + slave.Name(), TTY: slave.Name(), ChildPID: s.cmd.Process.Pid}
	slave.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 1<<16)
		for {
			for s.paused.Load() {
				time.Sleep(time.Millisecond)
			}
			n, err := master.Read(buf[:s.size.Load()])
			s.mu.Lock()
			s.got = append(s.got, buf[:n]...)
			s.mu.Unlock()
			if err != nil {
				return
			}
			time.Sleep(time.Duration(s.delay.Load()))
		}
	}()
	t.Cleanup(func() {
		s.paused.Store(false)
		s.delay.Store(0)
		s.stop()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("the reader didn't stop")
		}
		master.Close()
	})
	return s
}

func (s *screen) stop() {
	s.cmd.Process.Kill()
	s.cmd.Wait()
}

func (s *screen) bytes() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return bytes.Clone(s.got)
}

// settled returns everything written to the pane so far. Silence alone doesn't
// show that it all arrived, because a busy machine can hold up the reader. So
// settled then writes a marker of its own and waits for it: a terminal keeps
// bytes in order, so whatever was written before the marker is there too.
func (s *screen) settled() []byte {
	s.t.Helper()
	last, since := -1, time.Now()
	for time.Since(since) < 40*time.Millisecond {
		if n := len(s.bytes()); n != last {
			last, since = n, time.Now()
		}
		time.Sleep(2 * time.Millisecond)
	}
	marker := []byte("<settled>")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	fd, err := unix.Open(s.pane.TTY, unix.O_WRONLY|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err == nil {
		err = send(ctx, fd, [][]byte{marker})
	}
	for ; err == nil; err = ctx.Err() {
		if got, ok := s.take(marker); ok {
			return got
		}
		time.Sleep(time.Millisecond)
	}
	s.t.Errorf("the marker didn't arrive: %v", err)
	return s.bytes()
}

// take removes the marker, and returns what came before it.
func (s *screen) take(marker []byte) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	before, after, ok := bytes.Cut(s.got, marker)
	if !ok {
		return nil, false
	}
	before = bytes.Clone(before)
	s.got = slices.Concat(before, after)
	return before, true
}

func (s *screen) waitFor(t *testing.T, text string) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if bytes.Contains(s.bytes(), []byte(text)) {
			return
		}
	}
	t.Fatalf("never received %q; got %d bytes", text, len(s.bytes()))
}

func panesOf(screens ...*screen) []rex.Pane {
	var out []rex.Pane
	for _, s := range screens {
		out = append(out, s.pane)
	}
	return out
}

type colors struct {
	set      map[string]string
	paints   int
	resets   int
	garbled  int
	open     bool
	text     string
	lastCode string
}

var (
	goodColor  = regexp.MustCompile(`^(1[0-279]|4;\d{1,3});(#[0-9a-f]{6})$`)
	resetCodes = map[string]string{"110": "10", "111": "11", "112": "12", "117": "17", "119": "19"}
)

func read(b []byte) colors {
	c := colors{set: map[string]string{}}
	s := string(b)
	for s != "" {
		if rest, ok := strings.CutPrefix(s, "\x1b\\"); ok { // a terminator on its own does nothing
			s = rest
			continue
		}
		rest, ok := strings.CutPrefix(s, "\x1b]")
		if !ok {
			if s == "\x1b" {
				c.open = true
				return c
			}
			c.text, s = c.text+s[:1], s[1:]
			continue
		}
		end := strings.IndexByte(rest, '\x1b')
		if end < 0 || end == len(rest)-1 {
			c.open = true
			return c
		}
		code := rest[:end]
		s = rest[end:]
		if m := goodColor.FindStringSubmatch(code); m != nil && strings.HasPrefix(s, "\x1b\\") {
			c.set[m[1]], c.lastCode = m[2], code
			if m[1] == "11" {
				c.paints++
			}
		} else if code == "104" {
			for k := range c.set {
				if strings.HasPrefix(k, "4;") {
					delete(c.set, k)
				}
			}
			c.lastCode = code
		} else if k := resetCodes[code]; k != "" {
			delete(c.set, k)
			if code == "119" {
				c.resets++
			}
			c.lastCode = code
		} else {
			c.garbled++
		}
	}
	return c
}

func (c colors) clean() bool { return len(c.set) == 0 && !c.open }

func (c colors) shows(n uint8) error {
	th := sample(n)
	want := map[string]string{"10": th.Foreground.Hex(), "11": th.Background.Hex(), "12": th.Cursor.Hex(), "17": th.SelectionBG.Hex(), "19": th.SelectionFG.Hex()}
	for i, p := range th.Palette256() {
		want[fmt.Sprintf("4;%d", i)] = p.Hex()
	}
	for k, v := range want {
		if c.set[k] != v {
			return fmt.Errorf("%s is %q, want %q", k, c.set[k], v)
		}
	}
	if c.open {
		return fmt.Errorf("ends inside a code")
	}
	return nil
}

func TestColorModel(t *testing.T) {
	paint := string(bytes.Join(paintFor(sample(3)), nil))
	c := read([]byte("hi" + paint))
	if err := c.shows(3); err != nil || c.paints != 1 || c.garbled != 0 || c.text != "hi" {
		t.Errorf("%v, %+v", err, c)
	}
	if c := read([]byte(paint + resets)); !c.clean() || c.resets != 1 || c.garbled != 0 {
		t.Errorf("%+v", c)
	}
	if c := read([]byte(paint[:105])); !c.open {
		t.Error("missed an unfinished code")
	}
	if c := read([]byte(paint[:105] + terminator + resets)); !c.clean() || c.garbled != 1 {
		t.Errorf("%+v", c)
	}
	if c := read([]byte(resets + paint)); c.clean() {
		t.Error("missed a paint after the reset")
	}
}

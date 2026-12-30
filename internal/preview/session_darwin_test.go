package preview

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/d-daemon/hexrex/internal/rex"
)

type buffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *buffer) Write(p []byte) (int, error) { b.mu.Lock(); defer b.mu.Unlock(); return b.b.Write(p) }
func (b *buffer) colors() colors              { b.mu.Lock(); defer b.mu.Unlock(); return read(b.b.Bytes()) }

func start(t *testing.T, panes ...rex.Pane) (*Session, *buffer, string) {
	t.Helper()
	own, path := &buffer{}, filepath.Join(t.TempDir(), "state", "recovery.json")
	return New(panes, own, path), own, path
}

func restore(t *testing.T, s *Session) {
	t.Helper()
	if err := s.Restore(context.Background()); err != nil {
		t.Error(err)
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out: %s", what)
}

const lastOfPaint = "\x1b]4;255;"

func TestShowAndRestore(t *testing.T) {
	a, b := newScreen(t), newScreen(t)
	s, own, path := start(t, panesOf(a, b)...)
	restore(t, s)
	if own.b.Len() != 0 || !gone(path) {
		t.Error("Restore before any Show did something")
	}
	s.Show(sample(1))
	if err := own.colors().shows(1); err != nil {
		t.Errorf("own pane when Show returns: %v", err)
	}
	for _, x := range []*screen{a, b} {
		x.waitFor(t, lastOfPaint)
		if err := read(x.settled()).shows(1); err != nil {
			t.Error(err)
		}
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("recovery file: %v", err)
	}
	restore(t, s)
	if !gone(path) {
		t.Error("the recovery file is still there")
	}
	for i, c := range []colors{own.colors(), read(a.settled()), read(b.settled())} {
		if !c.clean() || c.garbled != 0 || c.paints != 1 || c.text != "" {
			t.Errorf("pane %d after Restore: %+v", i, c)
		}
	}
	s.Show(sample(2))
	eventually(t, "second preview", func() bool { return read(a.bytes()).shows(2) == nil })
	if gone(path) {
		t.Error("no recovery file for the second preview")
	}
	restore(t, s)
	if s.Skipped() != 0 {
		t.Errorf("Skipped = %d", s.Skipped())
	}
}

func TestQuickMovesPaintOnce(t *testing.T) {
	a := newScreen(t)
	s, own, _ := start(t, a.pane)
	for i := range 100 {
		s.Show(sample(uint8(i)))
	}
	a.waitFor(t, lastOfPaint)
	c := read(a.settled())
	if err := c.shows(99); err != nil || c.paints != 1 {
		t.Errorf("%v, %d paints", err, c.paints)
	}
	if own.colors().paints != 100 {
		t.Errorf("own pane: %d paints", own.colors().paints)
	}
	s.Show(sample(101))
	time.Sleep(80 * time.Millisecond)
	s.Show(sample(102))
	eventually(t, "the last theme", func() bool { return read(a.bytes()).shows(102) == nil })
	if c := read(a.settled()); c.paints != 3 {
		t.Errorf("%d paints, want 3", c.paints)
	}
	restore(t, s)
}

func TestSlowReaderGetsEverything(t *testing.T) {
	a := newScreen(t)
	a.size.Store(128)
	a.delay.Store(int64(2 * time.Millisecond))
	s, _, _ := start(t, a.pane)
	s.Show(sample(1))
	a.waitFor(t, "\x1b]4;30;")
	for i := 2; i <= 5; i++ {
		s.Show(sample(uint8(i)))
		time.Sleep(35 * time.Millisecond)
	}
	eventually(t, "the newest theme", func() bool { return read(a.bytes()).shows(5) == nil })
	if c := read(a.settled()); c.garbled != 0 || c.paints > 4 {
		t.Errorf("%d garbled codes, %d paints", c.garbled, c.paints)
	}
	restore(t, s)
	if c := read(a.settled()); !c.clean() || c.garbled != 0 {
		t.Errorf("%+v", c)
	}
}

func TestBlockedPane(t *testing.T) {
	stuck, free := newScreen(t), newScreen(t)
	stuck.paused.Store(true)
	s, _, path := start(t, panesOf(stuck, free)...)
	begin := time.Now()
	s.Show(sample(1))
	if d := time.Since(begin); d > 100*time.Millisecond {
		t.Errorf("Show took %v", d)
	}
	free.waitFor(t, lastOfPaint)
	if d := time.Since(begin); d > 400*time.Millisecond {
		t.Errorf("the free pane waited %v", d)
	}
	eventually(t, "the blocked pane counts as skipped", func() bool { return s.Skipped() == 1 })
	if d := time.Since(begin); d < 500*time.Millisecond || d > 900*time.Millisecond {
		t.Errorf("gave up after %v", d)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	begin = time.Now()
	err := s.Restore(ctx)
	if d := time.Since(begin); err == nil || !strings.Contains(err.Error(), "1 pane still shows") || d > 450*time.Millisecond {
		t.Errorf("Restore gave %v after %v", err, d)
	}
	if !read(free.settled()).clean() {
		t.Error("the free pane wasn't reset")
	}
	var file struct{ Panes []struct{ TTY string } }
	b, _ := os.ReadFile(path)
	if json.Unmarshal(b, &file); len(file.Panes) != 1 || file.Panes[0].TTY != stuck.pane.TTY {
		t.Errorf("recovery file: %s", b)
	}

	stuck.paused.Store(false)
	before := len(stuck.settled())
	s.Show(sample(2))
	eventually(t, "the pane works again", func() bool { return read(stuck.bytes()).shows(2) == nil })
	if next := stuck.settled()[before:]; !bytes.HasPrefix(next, []byte(terminator+resets+"\x1b]10;")) {
		t.Errorf("after an abandoned paint came %q", next[:min(60, len(next))])
	}
	eventually(t, "a success lowers Skipped", func() bool { return s.Skipped() == 0 })
	restore(t, s)
	if !read(stuck.settled()).clean() || !gone(path) {
		t.Error("not clean at the end")
	}
}

func TestSecondRestoreFinishesTheFirst(t *testing.T) {
	a := newScreen(t)
	s, _, path := start(t, a.pane)
	s.Show(sample(1))
	a.waitFor(t, lastOfPaint)
	a.settled()
	a.paused.Store(true)
	fill(t, openForTest(t, a.pane.TTY))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	if err := s.Restore(ctx); err == nil || gone(path) {
		t.Fatalf("a blocked pane gave %v; file gone: %v", err, gone(path))
	}
	a.paused.Store(false)
	restore(t, s)
	if c := read(a.settled()); len(c.set) != 0 || !gone(path) {
		t.Errorf("%d colors left; file gone: %v", len(c.set), gone(path))
	}
}

func TestRestoreDuringTheWait(t *testing.T) {
	a := newScreen(t)
	s, own, path := start(t, a.pane)
	s.Show(sample(1))
	restore(t, s)
	time.Sleep(100 * time.Millisecond)
	if n := len(a.settled()); n != 0 || !gone(path) || !own.colors().clean() {
		t.Errorf("%d bytes arrived; recovery file gone: %v", n, gone(path))
	}
}

func TestRestoreAtRandomMoments(t *testing.T) {
	var wg sync.WaitGroup
	for range 5 {
		a, b := newScreen(t), newScreen(t)
		for _, x := range []*screen{a, b} {
			x.size.Store(256)
			x.delay.Store(int64(time.Millisecond))
		}
		s, own, path := start(t, panesOf(a, b)...)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 50 {
				s.Show(sample(uint8(i)))
				time.Sleep(25*time.Millisecond + rand.N(40*time.Millisecond))
				var both sync.WaitGroup
				for range 1 + i%2 {
					both.Add(1)
					go func() { defer both.Done(); restore(t, s) }()
				}
				both.Wait()
				if !own.colors().clean() || !gone(path) {
					t.Error("own pane or recovery file is left")
				}
				for _, x := range []*screen{a, b} {
					if c := read(x.settled()); !c.clean() {
						t.Errorf("round %d: %d colors left, last code %q", i, len(c.set), c.lastCode)
						return
					}
				}
			}
			if read(a.bytes()).paints < 20 {
				t.Error("hardly any paint started, so this tested little")
			}
		}()
	}
	wg.Wait()
}

func TestShowDuringRestore(t *testing.T) {
	a := newScreen(t)
	s, own, _ := start(t, a.pane)
	s.Show(sample(1))
	a.waitFor(t, "\x1b]11;")
	a.paused.Store(true)
	s.Show(sample(2))
	time.Sleep(60 * time.Millisecond)
	done := make(chan error)
	go func() { done <- s.Restore(context.Background()) }()
	time.Sleep(50 * time.Millisecond)
	before := own.colors().paints
	s.Show(sample(3))
	if own.colors().paints != before {
		t.Error("Show painted during Restore")
	}
	a.paused.Store(false)
	if err := <-done; err != nil {
		t.Error(err)
	}
	if c := read(a.settled()); !c.clean() || !own.colors().clean() {
		t.Errorf("%+v", c)
	}
}

func TestClosedPane(t *testing.T) {
	a, b := newScreen(t), newScreen(t)
	s, _, _ := start(t, panesOf(a, b)...)
	s.Show(sample(1))
	a.waitFor(t, lastOfPaint)
	a.stop()
	restore(t, s)
	s.Show(sample(2))
	eventually(t, "the closed pane counts as skipped", func() bool { return s.Skipped() == 1 })
	b.waitFor(t, "#100200")
	restore(t, s)

	c := newScreen(t)
	c.paused.Store(true)
	s, _, path := start(t, c.pane)
	s.Show(sample(1))
	time.Sleep(100 * time.Millisecond)
	c.stop()
	c.paused.Store(false)
	restore(t, s)
	if !gone(path) {
		t.Error("a closed pane is still in the recovery file")
	}
}

func TestOwnerChecks(t *testing.T) {
	a, other := newScreen(t), newScreen(t)
	regular := filepath.Join(t.TempDir(), "ttys001")
	os.WriteFile(regular, nil, 0o600)
	link := filepath.Join(t.TempDir(), "ttys002")
	os.Symlink(a.pane.TTY, link)
	s, _, _ := start(t,
		rex.Pane{BlockID: "no tty", ChildPID: a.pane.ChildPID},
		rex.Pane{BlockID: "file", TTY: regular, ChildPID: a.pane.ChildPID},
		rex.Pane{BlockID: "link", TTY: link, ChildPID: a.pane.ChildPID},
		rex.Pane{BlockID: "no process", TTY: a.pane.TTY},
		rex.Pane{BlockID: "wrong process", TTY: a.pane.TTY, ChildPID: other.pane.ChildPID})
	s.Show(sample(1))
	eventually(t, "all five are skipped", func() bool { return s.Skipped() == 5 })
	restore(t, s)
	if n := len(a.settled()); n != 0 {
		t.Errorf("%d bytes were written to a pane that failed the check", n)
	}

	s, _, _ = start(t, a.pane) // the process ID was reused after New
	s.panes[0].look = func(pid int) (process, error) {
		p, err := lookup(pid)
		p.start++
		return p, err
	}
	s.Show(sample(1))
	eventually(t, "a reused process ID is skipped", func() bool { return s.Skipped() == 1 })
	if n := len(a.settled()); n != 0 {
		t.Errorf("%d bytes were written after the process ID was reused", n)
	}
}

func TestNoRecoveryFileMeansNoPainting(t *testing.T) {
	a := newScreen(t)
	blocked := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocked, nil, 0o600)
	own := &buffer{}
	s := New([]rex.Pane{a.pane, {BlockID: "no tty"}}, own, filepath.Join(blocked, "recovery.json"))
	s.Show(sample(1))
	eventually(t, "both are skipped", func() bool { return s.Skipped() == 2 })
	if n := len(a.settled()); n != 0 || own.colors().shows(1) != nil {
		t.Errorf("%d bytes were written without a recovery file", n)
	}
	restore(t, s)
	if !own.colors().clean() {
		t.Error("own pane wasn't reset")
	}
}

func TestRecover(t *testing.T) {
	a, closed, stuck := newScreen(t), newScreen(t), newScreen(t)
	s, _, path := start(t, panesOf(a, closed, stuck)...)
	s.Show(sample(1))
	for _, x := range []*screen{a, closed, stuck} {
		x.waitFor(t, lastOfPaint)
		x.settled()
	}
	closed.stop()
	stuck.paused.Store(true)
	fd := openForTest(t, stuck.pane.TTY)
	fill(t, fd)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := Recover(ctx, path); err == nil {
		t.Error("no error for a blocked pane")
	}
	if !read(a.settled()).clean() {
		t.Error("a live pane wasn't reset")
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), stuck.pane.TTY+`"`) || strings.Contains(string(b), a.pane.TTY+`"`) || strings.Contains(string(b), closed.pane.TTY+`"`) {
		t.Errorf("recovery file: %s", b)
	}
	stuck.paused.Store(false)
	for range 2 {
		if err := Recover(context.Background(), path); err != nil {
			t.Error(err)
		}
	}
	if c := read(stuck.settled()); len(c.set) != 0 || !gone(path) {
		t.Errorf("%d colors left; file gone: %v", len(c.set), gone(path))
	}
}

func TestCancelStopsAWrite(t *testing.T) {
	a := newScreen(t)
	a.paused.Store(true)
	fd := openForTest(t, a.pane.TTY)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	begin := time.Now()
	err := writeAll(ctx, fd, bytes.Repeat([]byte("x"), 100_000))
	if d := time.Since(begin); !errors.Is(err, context.Canceled) || d > 120*time.Millisecond {
		t.Errorf("%v after %v", err, d)
	}
}

type gate struct {
	buffer
	open chan struct{}
}

func (g *gate) Write(p []byte) (int, error) { <-g.open; return g.buffer.Write(p) }

func TestOwnPaneShowAfterRestore(t *testing.T) {
	own := &gate{open: make(chan struct{})}
	s := New(nil, own, filepath.Join(t.TempDir(), "recovery.json"))
	var shows sync.WaitGroup
	for i := range 8 {
		shows.Add(1)
		go func() { defer shows.Done(); s.Show(sample(uint8(i))) }()
	}
	time.Sleep(50 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	begin := time.Now()
	s.Restore(ctx)
	if d := time.Since(begin); d > 150*time.Millisecond {
		t.Errorf("Restore waited %v for HexRex's own terminal", d)
	}
	close(own.open)
	shows.Wait()
	eventually(t, "own pane is reset", func() bool { return own.colors().clean() })
	time.Sleep(20 * time.Millisecond)
	if c := own.colors(); !c.clean() || c.paints != 1 {
		t.Errorf("%d colors left after %d paints", len(c.set), c.paints)
	}
}

func TestRestoreCutsAStuckPaint(t *testing.T) {
	a := newScreen(t)
	a.paused.Store(true)
	s, _, _ := start(t, a.pane)
	s.Show(sample(1))
	time.Sleep(80 * time.Millisecond)
	time.AfterFunc(150*time.Millisecond, func() { a.paused.Store(false) })
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	// The paint must stop at 100 ms. Its own limit would end it too late.
	begin := time.Now()
	if err := s.Restore(ctx); err != nil || time.Since(begin) > 280*time.Millisecond {
		t.Errorf("%v after %v", err, time.Since(begin))
	}
	b := a.settled()
	if !bytes.HasSuffix(b, []byte(terminator+resets)) || bytes.Contains(b, []byte(lastOfPaint)) {
		t.Errorf("the paint wasn't cut short, or the end isn't a full reset: %q", b[max(0, len(b)-80):])
	}
}

func TestRestoreWhileTheFileIsWritten(t *testing.T) {
	a := newScreen(t)
	s, _, path := start(t, a.pane)
	writing, done := make(chan struct{}), make(chan error, 1)
	var once sync.Once
	s.save = func(path string, panes []target) error {
		once.Do(func() {
			close(writing)
			time.Sleep(60 * time.Millisecond)
		})
		return writeRecovery(path, panes)
	}
	s.Show(sample(1))
	<-writing
	go func() { done <- s.Restore(context.Background()) }()
	if err := <-done; err != nil {
		t.Error(err)
	}
	if n := len(a.settled()); n != 0 || !gone(path) {
		t.Errorf("%d bytes were painted after Restore; file gone: %v", n, gone(path))
	}
}

func TestRecoverEndsACutCode(t *testing.T) {
	a := newScreen(t)
	info, err := lookup(a.pane.ChildPID)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "recovery.json")
	if err := writeRecovery(path, []target{{a.pane.BlockID, a.pane.TTY, a.pane.ChildPID, info.start}}); err != nil {
		t.Fatal(err)
	}
	half := bytes.Join(paintFor(sample(1)), nil)[:105]
	if err := writeAll(context.Background(), openForTest(t, a.pane.TTY), half); err != nil {
		t.Fatal(err)
	}
	if err := Recover(context.Background(), path); err != nil {
		t.Error(err)
	}
	if got := a.settled(); string(got[len(half):]) != terminator+resets {
		t.Errorf("after a cut code came %q", got[len(half):])
	}
}

// A pane that Recover couldn't reset stays in the recovery file, whatever the
// next HexRex does in other tabs.
func TestLeftoverPaneSurvivesTheNextSession(t *testing.T) {
	stuck, other := newScreen(t), newScreen(t)
	first, _, path := start(t, stuck.pane)
	first.Show(sample(1))
	stuck.waitFor(t, lastOfPaint)
	stuck.settled()
	stuck.paused.Store(true)
	fill(t, openForTest(t, stuck.pane.TTY))
	short := func() context.Context {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		t.Cleanup(cancel)
		return ctx
	}
	if err := Recover(short(), path); err == nil {
		t.Fatal("the pane wasn't stuck")
	}

	next := New([]rex.Pane{other.pane}, &buffer{}, path)
	next.Show(sample(2))
	other.waitFor(t, lastOfPaint)
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), stuck.pane.TTY+`"`) || !strings.Contains(string(b), other.pane.TTY+`"`) {
		t.Errorf("during the preview: %s", b)
	}
	restore(t, next)
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), stuck.pane.TTY+`"`) || strings.Contains(string(b), other.pane.TTY+`"`) {
		t.Errorf("after the preview: %s", b)
	}

	// In the same tab, closing HexRex resets the pane even if nothing painted it again.
	same := New([]rex.Pane{stuck.pane}, &buffer{}, path)
	stuck.paused.Store(false)
	stuck.settled()
	restore(t, same)
	if c := read(stuck.settled()); len(c.set) != 0 || !gone(path) {
		t.Errorf("%d colors left; file gone: %v", len(c.set), gone(path))
	}
}

func TestUnknownRecoveryFileIsKept(t *testing.T) {
	a := newScreen(t)
	path := recoveryFile(t, `{"version":2}`)
	s := New([]rex.Pane{a.pane}, &buffer{}, path)
	s.Show(sample(1))
	eventually(t, "the pane counts as skipped", func() bool { return s.Skipped() == 1 })
	restore(t, s)
	if b, _ := os.ReadFile(path); string(b) != `{"version":2}` || len(a.settled()) != 0 {
		t.Errorf("the file is now %s", b)
	}
}

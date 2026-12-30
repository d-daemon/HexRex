package preview

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	pause          = 30 * time.Millisecond // before painting other panes
	restoreDefault = time.Second
)

// send writes the chunks to an open terminal and closes it.
func send(ctx context.Context, fd int, chunks [][]byte) error {
	defer unix.Close(fd)
	for _, c := range chunks {
		if err := writeAll(ctx, fd, c); err != nil {
			return err
		}
	}
	return nil
}

// Session previews themes in HexRex's own pane and some others.
type Session struct {
	own          io.Writer
	recoveryPath string
	save         func(path string, panes []target) error // writeRecovery, except in tests
	panes        []*pane
	noTTY        int // panes that can't be painted at all

	mu        sync.Mutex
	round     int // goes up with each Restore, so that older work stops
	restoring int
	latest    [][]byte
	timer     *time.Timer
	blocked   bool // the recovery file couldn't be written

	ownMu      sync.Mutex // guards writes to own
	ownPainted bool

	fileMu   sync.Mutex // guards the recovery file
	hasFile  bool       // it exists
	complete bool       // and lists every pane
}

// New prepares a preview of other panes. own is HexRex's own terminal, and
// must be the same *os.File that the interface draws to. Nothing is written
// before the first Show.
func New(panes []rex.Pane, own io.Writer, recoveryPath string) *Session {
	s := &Session{own: own, recoveryPath: recoveryPath, save: writeRecovery}
	for _, p := range panes {
		info, err := lookup(p.ChildPID)
		if err != nil || !ttyPath.MatchString(p.TTY) {
			s.noTTY++
			continue
		}
		s.panes = append(s.panes, &pane{target: target{p.BlockID, p.TTY, p.ChildPID, info.start}, look: lookup})
	}
	return s
}

// Show paints HexRex's own pane before it returns. The other panes follow
// after a short pause, with the newest theme only. During a Restore it does
// nothing.
func (s *Session) Show(t theme.Theme) {
	chunks := paintFor(t)
	s.mu.Lock()
	if s.restoring > 0 {
		s.mu.Unlock()
		return
	}
	round := s.round
	s.latest = chunks
	if s.timer != nil {
		s.timer.Stop()
	}
	s.timer = time.AfterFunc(pause, func() { s.paintOthers(round) })
	s.mu.Unlock()

	s.ownMu.Lock()
	defer s.ownMu.Unlock()
	if s.current(round) {
		s.ownPainted = true
		s.own.Write(bytes.Join(chunks, nil))
	}
}

// current reports whether no Restore has begun since a round.
func (s *Session) current(round int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.restoring == 0 && s.round == round
}

func (s *Session) paintOthers(round int) {
	if len(s.panes) == 0 {
		return
	}
	// Restore removes the file under the same lock, after it raises the
	// round. So a file can't be left behind by a paint that never happens.
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	if !s.current(round) {
		return
	}
	if !s.complete {
		var all []target
		for _, p := range s.panes {
			all = append(all, p.target)
		}
		err := s.save(s.recoveryPath, all)
		s.complete = err == nil
		s.hasFile = s.hasFile || s.complete
		s.mu.Lock()
		s.blocked = err != nil
		s.mu.Unlock()
		if err != nil {
			return
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.restoring > 0 || s.round != round {
		return
	}
	for _, p := range s.panes {
		p.paint(s.latest)
	}
}

// Skipped counts the other panes that don't show the preview.
func (s *Session) Skipped() int {
	s.mu.Lock()
	blocked := s.blocked
	s.mu.Unlock()
	n := s.noTTY
	for _, p := range s.panes {
		if blocked || p.skipped() {
			n++
		}
	}
	return n
}

// Restore stops the preview and puts every pane's colors back. Without a
// deadline in ctx, it takes at most a second. The session can be used again
// afterward. An error says how many panes still show preview colors; they
// stay in the recovery file.
func (s *Session) Restore(ctx context.Context) error {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, restoreDefault)
		defer cancel()
	}
	s.mu.Lock()
	s.restoring++
	s.round++
	s.latest = nil
	if s.timer != nil {
		s.timer.Stop()
	}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.restoring--
		s.mu.Unlock()
	}()

	own := make(chan struct{})
	go func() {
		defer close(own)
		s.ownMu.Lock()
		defer s.ownMu.Unlock()
		if s.ownPainted {
			s.own.Write([]byte(resets))
			s.ownPainted = false
		}
	}()
	deadline, _ := ctx.Deadline()
	grace := max(time.Until(deadline)/3, 0)
	var waiting []<-chan struct{}
	for _, p := range s.panes {
		waiting = append(waiting, p.reset(ctx, grace))
	}
	for _, done := range waiting {
		<-done // each stops within milliseconds of the deadline
	}
	select {
	case <-own:
	case <-ctx.Done(): // the terminal may be gone, so don't wait for it
	}

	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	var left []target
	for _, p := range s.panes {
		if p.left() {
			left = append(left, p.target)
		}
	}
	if s.hasFile {
		// If this fails, the file lists panes that are clean. Resetting those
		// again later does no harm.
		err := s.save(s.recoveryPath, left)
		s.hasFile = len(left) > 0 || err != nil
		s.complete = false // the next preview must list every pane again
	}
	return stillPainted(len(left))
}

func stillPainted(n int) error {
	switch n {
	case 0:
		return nil
	case 1:
		return fmt.Errorf("1 pane still shows preview colors. Run hexrex restore.")
	}
	return fmt.Errorf("%d panes still show preview colors. Run hexrex restore.", n)
}

// ResetTerminal resets the colors of one terminal, such as the one that
// "hexrex restore" runs in. It first ends any code that a crash cut short.
func ResetTerminal(w io.Writer) error {
	_, err := io.WriteString(w, terminator+resets)
	return err
}

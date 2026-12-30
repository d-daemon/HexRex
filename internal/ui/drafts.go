package ui

import (
	"sync"
	"time"

	"github.com/d-daemon/hexrex/internal/mine"
)

const draftDelay = 500 * time.Millisecond // our own judgment

// drafter keeps the newest unfinished work and writes it to disk. After a
// signal, Run writes it from another goroutine than the editor's.
type drafter struct {
	mu      sync.Mutex
	lib     *mine.Library
	entry   mine.Entry
	pending bool
	remove  bool // the work is back to where it started
}

// draftMsg says that it's time to write, unless there was a newer change.
type draftMsg struct{ seq int }

func (d *drafter) set(e mine.Entry, unchanged bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.entry, d.pending, d.remove = e, true, unchanged
}

// forget drops what wasn't written, after the theme was saved or deleted.
func (d *drafter) forget() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pending = false
}

func (d *drafter) flush() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.pending || d.lib == nil {
		return nil
	}
	d.pending = false
	if d.remove {
		return d.lib.DeleteDraft(d.entry.ID)
	}
	return d.lib.SaveDraft(d.entry)
}

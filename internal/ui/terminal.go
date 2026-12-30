package ui

import (
	"os"
	"sync"
)

// Terminal is HexRex's own terminal. Bubble Tea draws to it while the preview
// session writes color codes to it, so each Write goes through a lock.
//
// It doesn't embed *os.File, because that has other methods that write
// without the lock.
type Terminal struct {
	mu sync.Mutex
	f  *os.File
}

func NewTerminal(f *os.File) *Terminal { return &Terminal{f: f} }

func (t *Terminal) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.f.Write(p)
}

func (t *Terminal) Read(p []byte) (int, error) { return t.f.Read(p) }
func (t *Terminal) Close() error               { return t.f.Close() }

// Fd lets Bubble Tea see that this is a terminal, and ask for its size.
func (t *Terminal) Fd() uintptr { return t.f.Fd() }

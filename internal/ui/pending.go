package ui

import (
	"context"
	"time"

	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/save"
)

const (
	// A held Enter that opened HexRex or its menu must not also save. macOS
	// starts repeating a held key after about 375 ms.
	settleTime   = 450 * time.Millisecond
	watchEvery   = 50 * time.Millisecond
	refreshAfter = 5 * time.Minute // the plugin refuses a file that is 10 minutes old
	readLimit    = 2 * time.Second

	notPickedUp = "Rex missed that. Choose HexRex: Browse Themes in the palette, then press Enter."
)

// pending is a step on offer to the plugin. Rex handles the Enter that saves:
// the plugin takes pending.json, and HexRex notices that it's gone.
type pending struct {
	step    save.Request
	waiting bool
	offered time.Time
	seq     int // counts offers, so an old timer does nothing
}

func (p *pending) put(m *model, step save.Request) error {
	p.offered = time.Now()
	step.BlockID, step.Created = m.deps.BlockID, p.offered
	p.step = step
	if m.gate.closed.Load() || !m.deps.Loaded {
		return nil
	}
	err := save.WritePending(m.deps.Store.Dir(), step)
	p.waiting = err == nil
	return err
}

func (p *pending) takeBack(dir string) (taken bool) {
	if p.waiting {
		taken, _ = save.Withdraw(dir) // it goes stale by itself if this fails
	}
	p.end()
	return taken
}

func (p *pending) end() { p.waiting, p.seq = false, p.seq+1 }

func (p *pending) gone(dir string) bool { return p.waiting && save.Taken(dir) }

func (p *pending) old() bool { return !within(refreshAfter, p.offered) }

// within compares the times on the wall, as the plugin does. The other clock
// stops while the Mac sleeps.
func within(limit time.Duration, since time.Time) bool {
	age := time.Now().Round(0).Sub(since.Round(0))
	return age >= 0 && age <= limit
}

// readRex reads Rex's settings. It takes a moment, so only commands use it.
func (m *model) readRex() save.State {
	ctx, cancel := context.WithTimeout(context.Background(), readLimit)
	defer cancel()
	return save.Read(ctx, m.deps.Rex)
}

// restorePanes resets painted panes, which ignore a new theme until then.
func (m *model) restorePanes() error {
	ctx, cancel := context.WithTimeout(context.Background(), restoreLimit)
	defer cancel()
	return m.gate.p.Restore(ctx)
}

// confirm checks what Rex did with a step. With apply, it does the step first,
// without the plugin. That needs Remote Control.
func confirm(client rex.Client, step save.Request, apply bool) (save.Result, error) {
	if apply {
		if err := save.Apply(context.Background(), client, step); err != nil {
			return save.Result{}, err
		}
	}
	return save.Confirm(context.Background(), client, step)
}

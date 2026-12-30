package ui

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/d-daemon/hexrex/internal/catalog"
	"github.com/d-daemon/hexrex/internal/mine"
	"github.com/d-daemon/hexrex/internal/rex"
	"github.com/d-daemon/hexrex/internal/store"
	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	restoreLimit = time.Second
	signalLimit  = 300 * time.Millisecond // Rex allows under a second
)

type Deps struct {
	Catalog *catalog.Catalog
	Store   *store.Store
	Preview Previewer
	Output  *Terminal
	Input   *os.File // nil means standard input
	NoColor bool
	Notice  string

	Download   Downloader // nil if there's nothing to download
	Downloaded bool
	HasOld     bool

	Mine *mine.Library // the user's own themes; nil turns the builder off

	Rex     rex.Client // nil if Rex wasn't found
	BlockID string
	Loaded  bool // the plugin opened HexRex, so Rex handles Enter
}

type Previewer interface {
	Show(theme.Theme)
	Restore(context.Context) error
	Skipped() int
}

type Downloader interface {
	Offer() catalog.Offer
	Fetch(context.Context) ([]theme.Theme, error)
	Remove(id string) error
}

type gate struct {
	p      Previewer
	mu     sync.Mutex
	closed atomic.Bool
	once   sync.Once
	first  func()
}

func (g *gate) Show(t theme.Theme) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.closed.Load() {
		g.p.Show(t)
	}
}

// close blocks every later Show, and then restores the colors. Calling it
// again only restores again.
func (g *gate) close(ctx context.Context) error {
	g.closed.Store(true)
	g.once.Do(func() {
		if g.first != nil {
			g.first()
		}
		// Let a Show that already started finish, but not for long: the
		// terminal may be gone.
		idle := make(chan struct{})
		go func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			close(idle)
		}()
		select {
		case <-idle:
		case <-time.After(50 * time.Millisecond):
		}
	})
	return g.p.Restore(ctx)
}

func (g *gate) closeWithin(limit time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	return g.close(ctx)
}

func Run(ctx context.Context, d Deps) error {
	return runModel(ctx, newModel(d, &gate{p: d.Preview}))
}

// finish puts the colors back, and only then writes unfinished work: Rex
// allows little time, and wrong colors are worse.
func (m *model) finish(limit time.Duration) error {
	return errors.Join(m.gate.closeWithin(limit), m.drafts.flush())
}

func runModel(ctx context.Context, m *model) error {
	d := m.deps
	options := []tea.ProgramOption{
		tea.WithContext(ctx), tea.WithOutput(d.Output), tea.WithoutSignalHandler(),
		tea.WithColorProfile(colorprofile.TrueColor), // Rex supports it; don't guess from the environment
	}
	if d.Input != nil {
		options = append(options, tea.WithInput(d.Input))
	}
	p := tea.NewProgram(m, options...)

	// Restoring can't wait for Bubble Tea to shut down, so catch these here.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(signals)

	done := make(chan error, 1)
	go func() {
		_, err := p.Run()
		done <- err
	}()
	select {
	case sig := <-signals:
		err := m.finish(signalLimit)
		if sig != syscall.SIGHUP { // after that one, the terminal is gone
			go p.Quit()
			select {
			case <-done:
			case <-time.After(signalLimit):
			}
		}
		return err
	case err := <-done:
		err = errors.Join(err, m.finish(restoreLimit))
		// Not worth an error message: the next start opens another tab.
		_ = d.Store.SetLastTab(m.tabs[m.active].ID)
		return err
	}
}

// Package rex is the only package that runs the rex program or reads Rex's
// settings. It never writes settings and never uses a shell.
package rex

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/d-daemon/hexrex/internal/theme"
)

// Client is what HexRex needs from Rex. rextest.Fake is one for tests.
type Client interface {
	// PanesInWindow lists the terminal panes of one tab, without HexRex's
	// own. An empty session or window means the one HexRex runs in.
	PanesInWindow(ctx context.Context, session, window string) ([]Pane, error)
	// CurrentThemes returns the theme IDs in use. With ErrPrefsUnknown, one
	// of them may still be set.
	CurrentThemes(ctx context.Context) (light, dark string, err error)
	// CustomThemes lists the user's saved themes. Colors is usable only if
	// Colors.Name isn't empty.
	CustomThemes(ctx context.Context) ([]SavedTheme, error)
	// Appearance returns Rex's Color Scheme setting, which is "auto", "light"
	// or "dark", and which of light and dark that shows right now. What
	// couldn't be read is empty.
	Appearance(ctx context.Context) (scheme, visible string)
	// Import, SetSlot and SetScheme need Remote Control. Confirm the result afterward
	// with CurrentThemes and CustomThemes.
	Import(ctx context.Context, path string) error
	SetSlot(ctx context.Context, light bool, id string) error
	SetScheme(ctx context.Context, scheme string) error
	// RemoteControl tells what the last of those three showed.
	RemoteControl(ctx context.Context) (State, error)
}

// Pane is a terminal pane at the moment it was listed.
type Pane struct {
	BlockID, TTY string // TTY is a full path, or empty if it wasn't found
	ChildPID     int
}

// SavedTheme is a custom theme in Rex. Colors never has Light. Its cursor text
// and selection colors count only with AllColors.
type SavedTheme struct {
	ID, Name, Appearance string
	Colors               theme.Theme
	AllColors            bool
}

// State says whether Rex accepts actions from the command line.
type State int

const (
	Unknown State = iota
	On
	Off
)

var (
	ErrNotFound         = errors.New("the rex program wasn't found")
	ErrNoApp            = errors.New("couldn't tell which Rex app to use")
	ErrRemoteControlOff = errors.New("Remote Control is off in Rex")
	ErrPrefsUnknown     = errors.New("couldn't read this from Rex's settings")
)

// Options configures New.
type Options struct {
	ClientID string        // HEXREX_CLIENT; empty means find the app
	OwnBlock string        // REX_BLOCK; this pane is left out
	Timeout  time.Duration // per call; 0 means 2 seconds, and 5 for an import

	// Paths for tests. Empty means the real program.
	RexPath, PSPath, DefaultsPath string
}

type client struct {
	opts          Options
	importTimeout time.Duration

	mu     sync.Mutex
	remote State
}

// New finds the rex program, but doesn't run it.
func New(opts Options) (Client, error) {
	path, err := FindRex(opts)
	if err != nil {
		return nil, err
	}
	opts.RexPath = path
	c := &client{opts: opts, importTimeout: opts.Timeout}
	if opts.Timeout == 0 {
		c.opts.Timeout, c.importTimeout = 2*time.Second, 5*time.Second
	}
	if opts.PSPath == "" {
		c.opts.PSPath = "/bin/ps"
	}
	if opts.DefaultsPath == "" {
		c.opts.DefaultsPath = "/usr/bin/defaults"
	}
	return c, nil
}

// usable reports whether text from outside is safe as an ID or a path.
func usable(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool { return unicode.In(r, unicode.Cc, unicode.Cf) || r == unicode.ReplacementChar })
}

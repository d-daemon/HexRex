package rex

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/d-daemon/hexrex/internal/theme"
)

type Client interface {
	// It leaves out HexRex's own pane. An empty session or window means the one
	// HexRex runs in.
	PanesInWindow(ctx context.Context, session, window string) ([]Pane, error)
	Settings(ctx context.Context) Settings
	// These three need Remote Control. Confirm the result afterward with Settings.
	Import(ctx context.Context, path string) error
	SetSlot(ctx context.Context, light bool, id string) error
	SetScheme(ctx context.Context, scheme string) error
}

type Pane struct {
	BlockID, TTY string // TTY is a full path, or empty if it wasn't found
	ChildPID     int
}

type Settings struct {
	Light, Dark string // IDs of the themes in use, or empty if unknown
	Scheme      string // Rex's Color Scheme: auto, light, dark, or empty if unknown
	Visible     string // which of light and dark it shows now, or empty if unknown
	Themes      []SavedTheme
	ThemesKnown bool
}

func (s Settings) Known() bool { return s.Light != "" && s.Dark != "" }

// SavedTheme is a custom theme in Rex. Colors is usable only if Colors.Name
// isn't empty, and never has Light. Its cursor text and selection colors count
// only with AllColors.
type SavedTheme struct {
	ID, Name, Appearance string
	Colors               theme.Theme
	AllColors            bool
}

var (
	ErrNotFound         = errors.New("the rex program wasn't found")
	ErrNoApp            = errors.New("couldn't tell which Rex app to use")
	ErrRemoteControlOff = errors.New("Remote Control is off in Rex")
)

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
}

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

func usable(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool { return unicode.In(r, unicode.Cc, unicode.Cf) || r == unicode.ReplacementChar })
}

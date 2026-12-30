package rex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const cliTimeout = 10 * time.Second

// CLI runs the rex commands that manage Rex's config.
type CLI struct{ path string }

// Check is what "rex config check" says about a config file.
type Check struct {
	OK       bool     // no errors
	Actions  int      // -1 if the count wasn't found
	Problems []string // errors and warnings, safe to show
}

// NewCLI finds the rex program, but doesn't run it.
func NewCLI(opts Options) (*CLI, error) {
	path, err := FindRex(opts)
	if err != nil {
		return nil, err
	}
	return &CLI{path}, nil
}

// Path is where the rex program is.
func (c *CLI) Path() string { return c.path }

func (c *CLI) run(ctx context.Context, args ...string) (result, error) {
	var env []string
	for _, v := range os.Environ() {
		// With this set, "rex actions" lists the app's actions instead.
		if !strings.HasPrefix(v, "REX_CLIENT=") {
			env = append(env, v)
		}
	}
	return runWith(ctx, env, cliTimeout, c.path, append([]string{"--autostart=false"}, args...)...)
}

var actionCount = regexp.MustCompile(`(?m)^actions: (\d{1,6})$`)

// ConfigCheck loads a config file without changing anything.
func (c *CLI) ConfigCheck(ctx context.Context, path string) (Check, error) {
	r, err := c.run(ctx, "config", "check", path)
	if err != nil {
		return Check{}, err
	}
	out := Check{OK: r.code == 0, Actions: -1}
	if m := actionCount.FindSubmatch(r.stdout); m != nil {
		out.Actions, _ = strconv.Atoi(string(m[1]))
	}
	for _, line := range strings.Split(string(r.stdout)+"\n"+string(r.rawStderr), "\n") {
		if low := strings.ToLower(line); strings.HasPrefix(low, "error") || strings.HasPrefix(low, "warning") {
			out.Problems = append(out.Problems, CleanLine(line))
		}
	}
	return out, nil
}

// ConfigReload makes the running server read its config again.
func (c *CLI) ConfigReload(ctx context.Context) error {
	r, err := c.run(ctx, "config", "reload")
	if err != nil {
		return err
	}
	return r.failure()
}

// Actions lists the names of the actions that the running server has loaded.
func (c *CLI) Actions(ctx context.Context) ([]string, error) {
	r, err := c.run(ctx, "actions")
	if err != nil {
		return nil, err
	}
	if err := r.failure(); err != nil {
		return nil, err
	}
	var names []string
	for _, line := range strings.Split(string(r.stdout), "\n") {
		if f := strings.Fields(line); len(f) > 0 && f[0] != "NAME" {
			names = append(names, CleanLine(f[0]))
		}
	}
	return names, nil
}

// Version returns the version of the installed Rex, such as "1.0.1".
func (c *CLI) Version(ctx context.Context) (string, error) {
	r, err := c.run(ctx, "version")
	if err != nil {
		return "", err
	}
	first, _, _ := strings.Cut(string(r.stdout), "\n")
	if v, ok := strings.CutPrefix(strings.TrimSpace(first), "rex "); ok && r.code == 0 {
		return CleanLine(v), nil
	}
	return "", errors.Join(r.failure(), fmt.Errorf("couldn't read Rex's version"))
}

// CleanLine makes one line of outside text safe to print. Unlike
// theme.CleanText, it keeps spaces and long lines.
func CleanLine(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) || r == unicode.ReplacementChar:
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 500 {
		s = string(r[:500]) + "…"
	}
	return s
}

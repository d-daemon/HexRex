package rex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/d-daemon/hexrex/internal/theme"
)

const (
	maxStdout = 16 << 20
	maxStderr = 64 << 10
)

type result struct {
	stdout    []byte
	stderr    string // cleaned and shortened, safe to show
	rawStderr []byte // never show this
	code      int
}

// limited keeps the first max bytes, and calls full once there are more.
type limited struct {
	buf  bytes.Buffer
	max  int
	over bool
	full func()
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.max - l.buf.Len(); len(p) > room {
		l.buf.Write(p[:room])
		if !l.over && l.full != nil {
			l.full()
		}
		l.over = true
	} else {
		l.buf.Write(p)
	}
	return len(p), nil
}

// run starts one program without a shell and waits for it. An exit code other
// than 0 isn't an error here.
func run(ctx context.Context, timeout time.Duration, path string, args ...string) (result, error) {
	return runWith(ctx, nil, timeout, path, args...)
}

// runWith is run with an environment. nil means HexRex's own.
func runWith(ctx context.Context, env []string, timeout time.Duration, path string, args ...string) (result, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	out, errOut := &limited{max: maxStdout, full: cancel}, &limited{max: maxStderr}
	cmd.Stdout, cmd.Stderr, cmd.Env = out, errOut, env
	// Don't wait forever for a leftover child that holds the output open.
	cmd.WaitDelay = 200 * time.Millisecond
	err := cmd.Run()
	r := result{stdout: out.buf.Bytes(), rawStderr: errOut.buf.Bytes(), stderr: theme.CleanText(errOut.buf.String())}
	name := filepath.Base(path)
	var exit *exec.ExitError
	switch {
	case out.over:
		return r, fmt.Errorf("%s sent too much output", name)
	case err == nil || errors.Is(err, exec.ErrWaitDelay):
		return r, nil
	case ctx.Err() != nil:
		return r, fmt.Errorf("%s didn't finish: %w", name, ctx.Err())
	case errors.As(err, &exit):
		r.code = exit.ExitCode()
		return r, nil
	}
	return r, err
}

// failure describes a call that ended with an exit code other than 0.
func (r result) failure() error {
	if r.code == 0 {
		return nil
	}
	if r.stderr == "" {
		return fmt.Errorf("Rex failed with exit code %d", r.code)
	}
	return fmt.Errorf("Rex says: %s", r.stderr)
}

// ask runs rex and reads its JSON reply into v.
func (c *client) ask(ctx context.Context, v any, args ...string) error {
	r, err := run(ctx, c.opts.Timeout, c.opts.RexPath, args...)
	if err != nil {
		return err
	}
	if err := r.failure(); err != nil {
		return err
	}
	if err := json.Unmarshal(r.stdout, v); err != nil {
		return fmt.Errorf("couldn't understand Rex's reply: %w", err)
	}
	return nil
}

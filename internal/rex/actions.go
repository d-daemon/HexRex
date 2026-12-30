package rex

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"
)

func (c *client) Import(ctx context.Context, path string) error {
	if !filepath.IsAbs(path) || !usable(path) {
		return fmt.Errorf("can't import a theme from %q", path)
	}
	return c.do(ctx, c.importTimeout, "client.theme.import", "path="+path)
}

func (c *client) SetSlot(ctx context.Context, light bool, id string) error {
	if !usable(id) {
		return fmt.Errorf("%q isn't a theme ID", id)
	}
	slot := "dark"
	if light {
		slot = "light"
	}
	return c.do(ctx, c.opts.Timeout, "client.setting.themes."+slot+".palette", "value="+id)
}

func (c *client) SetScheme(ctx context.Context, scheme string) error {
	if scheme != "auto" && scheme != "light" && scheme != "dark" {
		return fmt.Errorf("%q isn't a color scheme", scheme)
	}
	return c.do(ctx, c.opts.Timeout, "client.setting.interface.appearance.scheme", "value="+scheme)
}

func (c *client) do(ctx context.Context, timeout time.Duration, args ...string) error {
	app, err := c.app(ctx)
	if err != nil {
		return err
	}
	r, err := run(ctx, timeout, c.opts.RexPath, append([]string{"-C", app, "do"}, args...)...)
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return fmt.Errorf("Rex didn't answer in time. It may have made the change anyway: %w", err)
	}
	if err != nil {
		return err
	}
	if r.code == 1 && bytes.Contains(r.rawStderr, []byte("Remote Control")) {
		c.setRemote(Off)
		return ErrRemoteControlOff
	}
	if err := r.failure(); err != nil {
		return err
	}
	c.setRemote(On)
	return nil
}

func (c *client) setRemote(s State) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.remote = s
}

func (c *client) RemoteControl(context.Context) (State, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.remote, nil
}

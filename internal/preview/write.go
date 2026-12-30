package preview

import (
	"context"
	"errors"
	"time"

	"golang.org/x/sys/unix"
)

// writeAll writes everything, or stops when ctx is done. A terminal takes a
// full paint in many small pieces, so a short write is normal.
func writeAll(ctx context.Context, fd int, b []byte) error {
	for len(b) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := unix.Write(fd, b)
		if n > 0 {
			b = b[n:]
		}
		switch {
		case err == unix.EINTR, err == nil && n > 0:
		case err == unix.EAGAIN, err == nil:
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Millisecond):
			}
		default:
			return err
		}
	}
	return nil
}

// abandoned reports whether a write stopped because its time ran out. Any
// other error means the terminal is gone.
func abandoned(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

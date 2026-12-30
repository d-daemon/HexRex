package preview

import (
	"errors"
	"fmt"
	"regexp"

	"golang.org/x/sys/unix"
)

// process says when a process started and which terminal it's on.
type process struct {
	start int64 // microseconds
	tty   int64 // device number
}

// lookupFunc finds a running process.
type lookupFunc func(pid int) (process, error)

// target is a pane's terminal and the process that proves it's still that
// pane. A process ID alone isn't proof, because the system reuses them.
type target struct {
	BlockID string `json:"block_id"`
	TTY     string `json:"tty"`
	PID     int    `json:"child_pid"`
	Start   int64  `json:"child_start"`
}

var (
	ttyPath = regexp.MustCompile(`^/dev/ttys[0-9]+$`)

	// errGone means the terminal isn't this pane's anymore. Never write to it.
	errGone = errors.New("the pane is gone")
)

// open opens the terminal and then checks who owns it. In that order, a pane
// that closes in between makes the write fail instead of reaching a new owner.
func (t target) open(look lookupFunc) (fd int, err error) {
	if !ttyPath.MatchString(t.TTY) || t.PID <= 0 {
		return -1, errGone
	}
	for {
		fd, err = unix.Open(t.TTY, unix.O_WRONLY|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
		if err != unix.EINTR {
			break
		}
	}
	if err == unix.EMFILE || err == unix.ENFILE || err == unix.ENOMEM {
		return -1, err // HexRex's own trouble, not the pane's
	}
	if err != nil {
		return -1, fmt.Errorf("%w: %w", errGone, err)
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFCHR {
		unix.Close(fd)
		return -1, errGone
	}
	p, err := look(t.PID)
	if err != nil || p.start != t.Start || p.tty != int64(st.Rdev) {
		unix.Close(fd)
		return -1, errGone
	}
	return fd, nil
}

package preview

import (
	"errors"

	"golang.org/x/sys/unix"
)

const zombie = 5 // SZOMB in sys/proc.h

func lookup(pid int) (process, error) {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return process{}, err
	}
	if int(k.Proc.P_pid) != pid || k.Proc.P_stat == zombie {
		return process{}, errors.New("not running")
	}
	return process{start: k.Proc.P_starttime.Nano() / 1000, tty: int64(k.Eproc.Tdev)}, nil
}

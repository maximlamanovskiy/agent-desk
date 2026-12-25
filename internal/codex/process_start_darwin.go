package codex

import (
	"time"

	"golang.org/x/sys/unix"
)

const darwinZombie = 5

func processInfo(pid int) (time.Time, bool) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return time.Time{}, false
	}
	if info.Proc.P_stat == darwinZombie {
		return time.Time{}, true
	}
	if info.Proc.P_starttime.Sec <= 0 {
		return time.Time{}, false
	}
	return time.Unix(info.Proc.P_starttime.Unix()), false
}

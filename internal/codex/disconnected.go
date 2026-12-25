package codex

import (
	"errors"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func (Adapter) Disconnected(connection string, seen time.Time) bool {
	parts := strings.Split(connection, ":")
	if len(parts) != 3 || parts[0] == "launch" {
		return false
	}
	pid, err := strconv.ParseInt(parts[2], 10, 32)
	if err != nil || pid <= 1 {
		return false
	}
	if errors.Is(syscall.Kill(int(pid), 0), syscall.ESRCH) {
		return true
	}
	started, exited := processInfo(int(pid))
	return exited || (!seen.IsZero() && started.After(seen))
}

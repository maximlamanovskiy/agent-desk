package codex

import (
	"errors"
	"strconv"
	"strings"
	"syscall"
)

func (Adapter) Disconnected(connection string) bool {
	parts := strings.Split(connection, ":")
	if len(parts) != 3 || parts[0] == "launch" {
		return false
	}
	pid, err := strconv.ParseInt(parts[2], 10, 32)
	return err == nil && pid > 1 && errors.Is(syscall.Kill(int(pid), 0), syscall.ESRCH)
}

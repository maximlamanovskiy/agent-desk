package codex

import (
	"strconv"
	"strings"
	"syscall"
)

func (Adapter) Alive(connection string) bool {
	parts := strings.Split(connection, ":")
	if len(parts) != 3 {
		return false
	}
	pid, err := strconv.ParseInt(parts[2], 10, 32)
	return err == nil && pid > 1 && syscall.Kill(int(pid), 0) == nil
}

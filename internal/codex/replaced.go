package codex

import (
	"strconv"
	"strings"
	"time"
)

func (Adapter) Replaced(connection string, seen time.Time) bool {
	parts := strings.Split(connection, ":")
	if len(parts) != 3 || parts[0] == "launch" || seen.IsZero() {
		return false
	}
	pid, err := strconv.ParseInt(parts[2], 10, 32)
	if err != nil || pid <= 1 {
		return false
	}
	started, _ := processInfo(int(pid))
	return started.After(seen)
}

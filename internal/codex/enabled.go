package codex

import (
	"os"
	"strings"
)

func (Adapter) Enabled() bool {
	_, enabled := queueRemote()
	return enabled
}

func queueRemote() (string, bool) {
	remote := os.Getenv("AGENT_DESK_QUEUE")
	if remote == "local" {
		return "", true
	}
	return remote, strings.HasPrefix(remote, "unix:///")
}

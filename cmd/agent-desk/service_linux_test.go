package main

import (
	"strings"
	"testing"
)

func TestUnitPaths(t *testing.T) {
	t.Setenv("AGENT_DESK_LAUNCH", "desktop")
	t.Setenv("AGENT_DESK_QUEUE", "local")
	unit, err := userUnit("/app name/100%/agent-desk", "/home/a", "/data/test profile")
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`ExecStart="/app name/100%%/agent-desk" serve`, `Environment="AGENT_DESK_PROFILE=/data/test profile"`, `Environment="AGENT_DESK_LAUNCH=desktop"`, `Environment="AGENT_DESK_QUEUE=local"`} {
		if !strings.Contains(unit, part) {
			t.Fatal("missing unit setting", part)
		}
	}
}
func TestRejectExtraDirectives(t *testing.T) {
	t.Parallel()
	if _, err := userUnit("/bin/agent-desk", "/home/a", "/home/a\nExecStartPost=bad"); err == nil {
		t.Fatal("accepted newline")
	}
}

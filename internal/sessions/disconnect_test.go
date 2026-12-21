package sessions

import (
	"agent-desk/internal/codex"
	"agent-desk/internal/contract"
	"os"
	"strconv"
	"testing"
)

func TestDisconnect(t *testing.T) {
	t.Parallel()
	db := database(t)
	for id, conn := range map[string]string{"gone": ":pane:2147483647", "live": ":pane:" + strconv.Itoa(os.Getpid()), "unknown": "launch:pending"} {
		c := event(id, conn, "SessionStart")
		c.Fields["agent"] = "codex"
		run(t, db, c)
	}
	changed, err := Disconnect(t.Context(), db, codex.Adapter{})
	if err != nil || !changed {
		t.Fatalf("disconnect: %v %v", changed, err)
	}
	result := run(t, db, contract.Command{Actor: "user", Op: "sessions"})
	active := result["sessions"].([]map[string]any)
	if len(active) != 2 || active[0]["sessionId"] != "live" || active[1]["sessionId"] != "unknown" {
		t.Fatal(active)
	}
}

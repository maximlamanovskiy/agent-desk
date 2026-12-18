package composition

import (
	"agent-desk/internal/contract"
	"testing"
)

func TestPromoteExistingSession(t *testing.T) {
	t.Parallel()
	d := databaseFor(t)
	cmd := contract.Command{Actor: "user", Op: "promoteDispatcher", Key: "promote", Fields: map[string]string{"sessionId": "a", "windowId": "733121D3-745D-4EC1-B107-250296827632"}}
	expectError(t, d, cmd, "forbidden")
	if _, e := d.Call(t.Context(), contract.Command{Actor: "a", Op: "observe", Key: "1", Fields: map[string]string{"event": "SessionStart", "connectionId": "current"}}); e != nil {
		t.Fatal(e)
	}
	cmd.Actor = "a"
	expectError(t, d, cmd, "forbidden")
	cmd.Actor = "user"
	if _, e := d.Call(t.Context(), cmd); e != nil {
		t.Fatal(e)
	}
	data, e := d.Call(t.Context(), contract.Command{Actor: "user", Op: "sessions"})
	if e != nil {
		t.Fatal(e)
	}
	rows := data["sessions"].([]map[string]any)
	if len(rows) != 1 || rows[0]["role"] != "dispatcher" || rows[0]["sessionId"] != "a" {
		t.Fatal(rows)
	}
}

package composition

import (
	"agent-desk/internal/contract"
	"testing"
)

func TestClosedDispatcherGroup(t *testing.T) {
	t.Parallel()
	d := databaseFor(t)
	call := func(actor, op string, fields map[string]string) contract.Result {
		t.Helper()
		r, e := d.Call(t.Context(), contract.Command{Actor: actor, Op: op, Key: op + fields["event"], Fields: fields})
		if e != nil {
			t.Fatalf("%s: %v", op, e)
		}
		return r
	}
	event := func(actor, name string) {
		call(actor, "observe", map[string]string{"event": name, "connectionId": "same"})
	}
	event("d", "SessionStart")
	call("user", "promoteDispatcher", map[string]string{"sessionId": "d"})
	event("w", "SessionStart")
	call("user", "pin", map[string]string{"workerId": "w", "dispatcherId": "d"})
	event("d", "SessionEnd")
	view := call("user", "sessions", nil)
	checkDisconnectedGroup(t, view)
	if len(call("user", "assignments", nil)["dispatchers"].([]string)) != 0 {
		t.Fatal("closed dispatcher offered for assignment")
	}
	event("w", "SessionEnd")
	empty := call("user", "sessions", nil)
	if len(empty["sessions"].([]map[string]any))+len(empty["externalGroups"].([]map[string]any)) != 0 {
		t.Fatal(empty)
	}
	event("d", "SessionStart")
	resumed := call("user", "sessions", nil)["sessions"].([]map[string]any)
	if len(resumed) != 1 || resumed[0]["role"] != "dispatcher" {
		t.Fatal(resumed)
	}
}

func checkDisconnectedGroup(t *testing.T, view contract.Result) {
	t.Helper()
	rows := view["sessions"].([]map[string]any)
	groups := view["externalGroups"].([]map[string]any)
	if len(rows) != 1 || rows[0]["sessionId"] != "w" {
		t.Fatal(view)
	}
	if len(groups) != 1 || groups[0]["id"] != "d" || groups[0]["offline"] != true {
		t.Fatal(groups)
	}
}

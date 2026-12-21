package composition

import (
	"agent-desk/internal/contract"
	"crypto/rand"
	"slices"
	"testing"
)

type pinFixture struct {
	*testing.T
	desk *Desk
}

func TestBulkPinScope(t *testing.T) {
	t.Parallel()
	p := newPinFixture(t, "a", "b", "closed", "reopened", "moved", "released", "busy", "pinned", "promoted")
	p.link("pin", "pinned")
	p.call("user", "grant", map[string]string{"dispatcherId": "other", "workerId": "busy", "assignmentId": "job", "mode": "once"})
	p.call("other", "assign", map[string]string{"taskId": "t", "assignmentId": "job", "workerId": "busy", "task": "test", "criterion": "done", "constraints": "local"})
	p.event("replacement", "SessionStart")
	p.call("user", "grant", map[string]string{"dispatcherId": "other", "workerId": "replacement", "assignmentId": "job", "mode": "once"})
	p.call("other", "transfer", map[string]string{"assignmentId": "job", "workerId": "replacement", "expectedRevision": "1"})
	view := p.call("d", "independent", nil)
	if !slices.Equal(view["sessionIds"].([]string), []string{"a", "b", "closed", "moved", "promoted", "released", "reopened"}) {
		t.Fatal(view)
	}
	ref := p.request(view)
	p.event("future", "SessionStart")
	p.event("closed", "SessionEnd")
	p.event("reopened", "SessionEnd")
	p.event("reopened", "SessionStart")
	p.link("pin", "moved")
	p.link("pin", "released")
	p.link("detach", "released")
	p.call("user", "promoteDispatcher", map[string]string{"sessionId": "promoted"})
	result := p.call("user", "decidePins", map[string]string{"reference": ref, "decision": "pin"})
	if result["pinned"] != int64(2) {
		t.Fatal(result)
	}
	pins := p.call("d", "assignments", nil)["pins"].([]map[string]any)
	if len(pins) != 2 || pins[0]["workerId"] != "a" || pins[1]["workerId"] != "b" {
		t.Fatal(pins)
	}
	p.call("user", "detach", map[string]string{"dispatcherId": "d", "workerId": "a"})
	if owner := p.call("d", "ownership", map[string]string{"workerId": "a"})["dispatcherId"]; owner != "" {
		t.Fatal(owner)
	}
}

func TestBulkPinConsent(t *testing.T) {
	t.Parallel()
	p := newPinFixture(t, "w")
	expectError(t, p.desk, contract.Command{Actor: "w", Op: "independent"}, "forbidden")
	view := p.call("d", "independent", nil)
	ref := p.request(view)
	f := map[string]string{"reference": ref, "decision": "pin"}
	expectError(t, p.desk, contract.Command{Actor: "d", Op: "decidePins", Key: "self", Fields: f}, "forbidden")
	p.call("user", "decidePins", map[string]string{"reference": ref, "decision": "decline"})
	expectError(t, p.desk, contract.Command{Actor: "user", Op: "decidePins", Key: "again", Fields: f}, "stale_revision")
	if pins := p.call("d", "assignments", nil)["pins"].([]map[string]any); len(pins) != 0 {
		t.Fatal(pins)
	}
	p.event("new", "SessionStart")
	expectError(t, p.desk, contract.Command{Actor: "d", Op: "requestPins", Key: "old", Fields: map[string]string{"batchId": "new", "snapshot": view["snapshot"].(string)}}, "stale_revision")
}

func newPinFixture(t *testing.T, workers ...string) pinFixture {
	t.Helper()
	p := pinFixture{t, databaseFor(t)}
	for _, id := range []string{"d", "other"} {
		p.event(id, "SessionStart")
		p.call("user", "promoteDispatcher", map[string]string{"sessionId": id})
	}
	for _, id := range workers {
		p.event(id, "SessionStart")
	}
	return p
}

func (p pinFixture) call(actor, op string, f map[string]string) contract.Result {
	p.Helper()
	r, err := p.desk.Call(p.Context(), contract.Command{Actor: actor, Op: op, Key: rand.Text(), Fields: f})
	if err != nil {
		p.Fatal(op, err)
	}
	return r
}

func (p pinFixture) event(id, event string) {
	p.Helper()
	p.call(id, "observe", map[string]string{"event": event, "connectionId": "same"})
}

func (p pinFixture) link(op, id string) {
	p.Helper()
	p.call("user", op, map[string]string{"workerId": id, "dispatcherId": "other"})
}

func (p pinFixture) request(view contract.Result) string {
	p.Helper()
	r := p.call("d", "requestPins", map[string]string{"snapshot": view["snapshot"].(string), "batchId": "test"})
	return r["reference"].(string)
}

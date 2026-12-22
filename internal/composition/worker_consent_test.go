package composition

import (
	"agent-desk/internal/contract"
	"testing"
)

func TestOneTimeGrantScope(t *testing.T) {
	t.Parallel()
	p := newPinFixture(t, "w", "other-worker")
	grant := map[string]string{"dispatcherId": "d", "workerId": "w", "mode": "once", "assignmentId": "job"}
	expectError(t, p.desk, contract.Command{Actor: "d", Op: "grant", Key: "self", Fields: grant}, "forbidden")
	p.call("user", "grant", grant)
	for _, tc := range []struct{ dispatcher, worker, id string }{
		{"other", "w", "job"}, {"d", "other-worker", "job"}, {"d", "w", "different"},
	} {
		f := map[string]string{"taskId": "t", "assignmentId": tc.id, "workerId": tc.worker, "task": "check", "criterion": "done", "constraints": "local"}
		expectError(t, p.desk, contract.Command{Actor: tc.dispatcher, Op: "assign", Key: "wrong", Fields: f}, "forbidden")
	}
	p.call("d", "assign", map[string]string{"taskId": "t", "assignmentId": "job", "workerId": "w", "task": "check", "criterion": "done", "constraints": "local"})
}

func TestReplacementNeedsCurrentResumeAndUserConfirmation(t *testing.T) {
	t.Parallel()
	p := newPinFixture(t, "w")
	p.call("user", "grant", map[string]string{"dispatcherId": "d", "workerId": "w", "mode": "once", "assignmentId": "job"})
	p.call("d", "assign", map[string]string{"taskId": "t", "assignmentId": "job", "workerId": "w", "task": "check", "criterion": "done", "constraints": "local"})
	replace := contract.Command{Actor: "user", Op: "replace", Key: "replace", Fields: map[string]string{"assignmentId": "job", "expectedRevision": "1", "stopped": "yes", "cwd": t.TempDir()}}
	expectError(t, p.desk, replace, "invalid_transition")
	p.call("d", "resume", map[string]string{"assignmentId": "job", "expectedRevision": "1", "note": "continue"})
	replace.Fields["expectedRevision"] = "2"
	replace.Actor = "d"
	expectError(t, p.desk, replace, "forbidden")
	replace.Actor = "user"
	delete(replace.Fields, "stopped")
	expectError(t, p.desk, replace, "invalid_transition")
	replace.Fields["stopped"] = "yes"
	expectError(t, p.desk, replace, "launch_disabled")
	p.call("w", "report", map[string]string{"assignmentId": "job", "expectedRevision": "2", "status": "delivered"})
	expectError(t, p.desk, replace, "stale_revision")
	replace.Fields["expectedRevision"] = "3"
	expectError(t, p.desk, replace, "invalid_transition")
}

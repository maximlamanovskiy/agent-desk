package assignments

import (
	"database/sql"
	"testing"

	"agent-desk/internal/assignments/models"
	"agent-desk/internal/contract"
)

func TestReservationUntilCancellationConfirmed(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	tx := journal(t)
	if err := RegisterDispatcher(ctx, tx, "d"); err != nil {
		t.Fatal(err)
	}
	run(t, tx, create("a", "", "2"))
	run(t, tx, create("b", "", ""))
	if _, err := BindWorker(ctx, tx, "a", "w"); err != nil {
		t.Fatal(err)
	}
	run(t, tx, command("user", "cancel", "expectedRevision", "2", "note", "stop"))
	if _, err := Apply(ctx, tx, create("c", "", "")); err == nil || err.Error() != contract.Fail("capacity_reached").Error() {
		t.Fatalf("quota: %v", err)
	}
	run(t, tx, command("w", "report", "expectedRevision", "3", "status", "cancelled"))
	run(t, tx, create("c", "", ""))
}

func TestHandoffRequiresSuccessorReceipt(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	tx := journal(t)
	if err := RegisterDispatcher(ctx, tx, "d"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"w", "next"} {
		run(t, tx, command("user", "grant", "workerId", id, "dispatcherId", "d", "mode", "once"))
	}
	run(t, tx, create("a", "w", ""))
	r := run(t, tx, command("d", "transfer", "workerId", "next", "expectedRevision", "1"))
	if r["workerId"] != "w" || r["notifyThread"] != "next" {
		t.Fatal(r)
	}
	run(t, tx, command("next", "report", "status", "delivered", "expectedRevision", "2"))
	if _, err := Apply(ctx, tx, command("d", "transfer", "workerId", "w", "expectedRevision", "3")); err == nil || err.Error() != contract.Fail("forbidden").Error() {
		t.Fatalf("reused grant: %v", err)
	}
	item := onlyAssignment(t, tx, "next")
	if item["workerId"] != "next" {
		t.Fatal(item)
	}
}

func TestAmendmentReopensReview(t *testing.T) {
	t.Parallel()
	a := models.Assignment{Stage: review, Worker: "w", Dispatcher: "d", Revision: 9}
	next, target, err := transition(a, command("w", "amend", "task", "audit", "criterion", "report", "constraints", "no commit", "note", "user cancelled commit"))
	if err != nil || target != "d" || next.Stage != working || next.Constraints != "no commit" {
		t.Fatal(next, target, err)
	}
	if _, _, err = transition(next, command("d", "review", "decision", "accepted")); err == nil || err.Error() != contract.Fail("invalid_transition").Error() {
		t.Fatalf("obsolete review: %v", err)
	}
}

func TestOnlyOneDispatcherCanClaimWorker(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := competingDispatchers(t)

	outcomes := make(chan error, 2)
	for _, id := range []string{"d1", "d2"} {
		go func() {
			c := create(id, "w", "")
			c.Actor, c.Fields["taskId"] = id, id
			outcomes <- execute(ctx, db, c)
		}()
	}
	first, second := <-outcomes, <-outcomes
	if first == nil {
		first, second = second, first
	}
	if first == nil || first.Error() != contract.Fail("forbidden").Error() || second != nil {
		t.Fatal(first, second)
	}
}

func competingDispatchers(t *testing.T) *sql.DB {
	t.Helper()
	ctx := t.Context()
	db := database(t, Schema)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, id := range []string{"d1", "d2"} {
		if err := RegisterDispatcher(ctx, tx, id); err != nil {
			t.Fatal(err)
		}
		run(t, tx, command("user", "grant", "workerId", "w", "dispatcherId", id, "assignmentId", id, "mode", "once"))
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestDetachPreservesActiveWorkerUntilAcceptance(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	tx := journal(t)
	if err := RegisterDispatcher(ctx, tx, "d"); err != nil {
		t.Fatal(err)
	}
	run(t, tx, command("user", "pin", "dispatcherId", "d", "workerId", "w"))
	run(t, tx, command("user", "grant", "dispatcherId", "d", "workerId", "w", "mode", "once"))
	run(t, tx, create("a", "w", ""))
	run(t, tx, command("user", "detach", "dispatcherId", "d", "workerId", "w"))
	if d, err := Owner(ctx, tx, "w"); err != nil || d != "d" {
		t.Fatal(d, err)
	}
	run(t, tx, command("w", "report", "expectedRevision", "1", "status", "delivered"))
	run(t, tx, command("w", "report", "expectedRevision", "2", "status", "working"))
	run(t, tx, command("w", "report", "expectedRevision", "3", "status", "review", "note", "result"))
	run(t, tx, command("d", "review", "expectedRevision", "4", "decision", "accepted"))
	if d, err := Owner(ctx, tx, "w"); err != nil || d != "" {
		t.Fatal(d, err)
	}
}

func TestWaitingAssignmentRejectsOtherChanges(t *testing.T) {
	t.Parallel()
	for _, c := range []contract.Command{
		command("d", "transfer", "workerId", "next"),
		command("user", "replace", "stopped", "yes"),
		command("user", "amend"),
		command("w", "amend"),
		command("w", "report", "status", "working"),
		command("d", "review", "decision", "returned"),
		command("d", "review", "decision", "awaiting_decision"),
	} {
		t.Run(c.Actor+"-"+c.Op+"-"+c.Fields["decision"], func(t *testing.T) {
			t.Parallel()
			a := models.Assignment{Stage: awaitingDecision, Worker: "w", Dispatcher: "d", Revision: 6}
			c.Fields["expectedRevision"] = "6"
			if err := authorize(a, c); err == nil || err.Error() != "invalid_transition" {
				t.Fatal(err)
			}
		})
	}
}

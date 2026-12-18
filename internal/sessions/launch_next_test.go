package sessions

import (
	"agent-desk/internal/contract"
	"database/sql"
	"testing"
)

func TestLaunchBoundOnlyOnce(t *testing.T) {
	t.Parallel()
	db := database(t)
	id := dryWorker(t, db)
	start := event("worker", "proc", "SessionStart")
	start.Fields["launchId"] = id
	if run(t, db, start)["bindAssignment"] != "a" {
		t.Fatal("launch did not bind")
	}
	start.Actor = "other"
	if run(t, db, start)["bindAssignment"] != nil {
		t.Fatal("launch bound twice")
	}
	status := run(t, db, contract.Command{Op: "launchStatus", Actor: "dispatcher", Fields: map[string]string{"operationId": id}})
	if status["sessionId"] != "worker" || status["status"] != "succeeded" {
		t.Fatal(status)
	}
}

func dryWorker(t *testing.T, db *sql.DB) string {
	t.Helper()
	ctx := t.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	r, err := createLaunch(ctx, tx, contract.Command{Op: "assign", Actor: "dispatcher", Fields: map[string]string{"assignmentId": "a", "cwd": t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = launchNext(ctx, db, "dry"); err != nil {
		t.Fatal(err)
	}
	return r["operationId"].(string)
}

func TestOnlyExactOpenWindowIsEligible(t *testing.T) {
	t.Parallel()
	reply := []byte(`{"ok":true,"result":{"windows":[{"id":"on-screen","open":true},{"id":"closed","open":false}]}}`)
	for _, tc := range []struct {
		id      string
		allowed bool
	}{{"on-screen", true}, {"closed", false}, {"on", false}, {"active", false}} {
		t.Run(tc.id, func(t *testing.T) {
			t.Parallel()
			if openWindow(reply, tc.id) != tc.allowed {
				t.Fatal("incorrect launch target")
			}
		})
	}
}

func TestInterruptedLaunch(t *testing.T) {
	t.Parallel()
	db := database(t)
	ctx := t.Context()
	_, e := db.ExecContext(ctx, "INSERT INTO desk_launches(id,owner,mode,cwd,name,detail) VALUES('id','user','agterm','/','test','starting')")
	if e != nil {
		t.Fatal(e)
	}
	if e = Recover(ctx, db); e != nil {
		t.Fatal(e)
	}
	r := run(t, db, contract.Command{Op: "launchStatus", Actor: "user", Fields: map[string]string{"operationId": "id"}})
	if r["detail"] != "uncertain" {
		t.Fatal(r)
	}
	run(t, db, contract.Command{Op: "reconcileLaunch", Actor: "user", Fields: map[string]string{"operationId": "id", "outcome": "absent"}})
	r = run(t, db, contract.Command{Op: "launchStatus", Actor: "user", Fields: map[string]string{"operationId": "id"}})
	if r["detail"] != "failed" {
		t.Fatal(r)
	}
}

func TestModeIsolation(t *testing.T) {
	t.Parallel()
	db := database(t)
	ctx := t.Context()
	_, e := db.ExecContext(ctx, "INSERT INTO desk_launches(id,owner,mode,cwd,name,detail) VALUES('id','user','agterm','/','test','reserved')")
	if e != nil {
		t.Fatal(e)
	}
	if e = launchNext(ctx, db, "dry"); e != nil {
		t.Fatal(e)
	}
	r := run(t, db, contract.Command{Op: "launchStatus", Actor: "user", Fields: map[string]string{"operationId": "id"}})
	if r["detail"] != "reserved" {
		t.Fatal(r)
	}
}

func TestDispatcherWindowRouting(t *testing.T) {
	t.Parallel()
	db := database(t)
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	window := "733121D3-745D-4EC1-B107-250296827632"
	c := contract.Command{Actor: "user", Op: "startDispatcher", Fields: map[string]string{"cwd": t.TempDir(), "windowId": window}}
	r, e := routedLaunch(t.Context(), tx, c)
	if e != nil {
		t.Fatal(e)
	}
	var got string
	if e = tx.QueryRowContext(t.Context(), "SELECT window_id FROM desk_windows WHERE kind='launch' AND id=?", r["operationId"]).Scan(&got); e != nil || got != window {
		t.Fatal(got, e)
	}
	c.Fields["windowId"] = "active"
	if _, e = routedLaunch(t.Context(), tx, c); e == nil || e.Error() != "window_required" {
		t.Fatal(e)
	}
}

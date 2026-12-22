package sessions

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/host"
	"agent-desk/internal/hosts/agterm"
	"agent-desk/internal/hosts/dry"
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
	r, err := createLaunch(ctx, tx, contract.Command{Op: "assign", Actor: "dispatcher", Fields: map[string]string{"assignmentId": "a", "cwd": t.TempDir()}}, testRuntime().Entries[0])
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err = testRuntime().LaunchNext(ctx, db); err != nil {
		t.Fatal(err)
	}
	return r["operationId"].(string)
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
	rt := testRuntime()
	rt.Entries = rt.Entries[:1]
	if _, e = rt.LaunchNext(ctx, db); e != nil {
		t.Fatal(e)
	}
	r := run(t, db, contract.Command{Op: "launchStatus", Actor: "user", Fields: map[string]string{"operationId": "id"}})
	if r["detail"] != "reserved" {
		t.Fatal(r)
	}
}

func TestDispatcherTargetRouting(t *testing.T) {
	t.Parallel()
	db := database(t)
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	window := "733121D3-745D-4EC1-B107-250296827632"
	c := contract.Command{Actor: "user", Op: "startDispatcher", Fields: map[string]string{"cwd": t.TempDir(), "target": window, "host": "agterm"}}
	rt := testRuntime()
	rt.Entries[1].Simulation = true
	r, e := rt.Reserve(t.Context(), tx, c)
	if e != nil {
		t.Fatal(e)
	}
	var got string
	if e = tx.QueryRowContext(t.Context(), "SELECT target FROM desk_routes WHERE kind='launch' AND id=?", r["operationId"]).Scan(&got); e != nil || got != window {
		t.Fatal(got, e)
	}
	c.Fields["target"] = "active"
	if _, e = rt.Reserve(t.Context(), tx, c); e == nil || e.Error() != "target_required" {
		t.Fatal(e)
	}
}

func testRuntime() Runtime {
	return Runtime{host.Registry{Entries: []host.Entry{{ID: "dry", Simulation: true, SessionHost: dry.Host{}}, {ID: "agterm", NeedsTarget: true, SessionHost: agterm.Host{}}}}}
}

func TestExistingThreadCannotClaimLaunch(t *testing.T) {
	t.Parallel()
	db := database(t)
	existing := event("existing", "proc", "SessionStart")
	run(t, db, existing)
	id := dryWorker(t, db)
	existing.Fields["launchId"] = id
	if run(t, db, existing)["bindAssignment"] != nil {
		t.Fatal("existing thread claimed a launch")
	}
	fresh := event("new", "proc", "SessionStart")
	fresh.Fields["launchId"] = id
	if run(t, db, fresh)["bindAssignment"] != "a" {
		t.Fatal("new worker lost its reservation")
	}
}

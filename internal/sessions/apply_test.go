package sessions

import (
	"agent-desk/internal/contract"
	"testing"
)

func TestOldSessionEndCannotDisconnectResumedThread(t *testing.T) {
	t.Parallel()
	db := database(t)
	run(t, db, event("thread", "old", "SessionStart"))
	run(t, db, event("thread", "new", "SessionStart"))
	run(t, db, event("thread", "old", "SessionEnd"))
	rows := run(t, db, contract.Command{Op: "sessions", Actor: "user"})["sessions"].([]map[string]any)
	if len(rows) != 1 || rows[0]["connectionId"] != "new" || rows[0]["state"] != "connected" {
		t.Fatal(rows)
	}
}

func TestMissedStart(t *testing.T) {
	t.Parallel()
	db := database(t)
	run(t, db, event("thread", "new", "UserPromptSubmit"))
	rows := run(t, db, contract.Command{Actor: "user", Op: "sessions"})["sessions"].([]map[string]any)
	if len(rows) != 1 || rows[0]["state"] != "working" {
		t.Fatal(rows)
	}
}

func TestEarlyHookRecovery(t *testing.T) {
	t.Parallel()
	db := database(t)
	ctx := t.Context()
	_, err := db.ExecContext(ctx, "INSERT INTO desk_launches(id,owner,mode,cwd,name,detail,proof) VALUES('id','user','agterm','/','test','starting','marker')")
	if err != nil {
		t.Fatal(err)
	}
	start := event("d", "new", "SessionStart")
	start.Fields["host"] = "agterm"
	terminal := "11111111-1111-4111-8111-111111111111"
	start.Fields["hostRef"], start.Fields["surface"], start.Fields["launchId"] = terminal, "pane", "marker"
	run(t, db, start)
	if err = Recover(ctx, db); err != nil {
		t.Fatal(err)
	}
	run(t, db, contract.Command{Actor: "user", Op: "reconcileLaunch", Fields: map[string]string{"operationId": "id", "outcome": "found", "reference": terminal}})
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	cmd, err := RecoverClaim(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	r, err := testRuntime().Apply(ctx, tx, cmd)
	if err != nil || r["registerDispatcher"] != "d" {
		t.Fatal(r, err)
	}
}

func TestMissedResumeStartAfterDisconnect(t *testing.T) {
	t.Parallel()
	db := database(t)
	run(t, db, event("s", "old", "SessionStart"))
	run(t, db, event("s", "old", "SessionEnd"))
	run(t, db, event("s", "new", "UserPromptSubmit"))
	run(t, db, event("s", "old", "Stop"))
	row := run(t, db, contract.Command{Actor: "user", Op: "sessions"})["sessions"].([]map[string]any)[0]
	if row["connectionId"] != "new" || row["state"] != "working" {
		t.Fatal(row)
	}
}

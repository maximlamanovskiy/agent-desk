package sessions

import (
	"agent-desk/internal/codex"
	"os"
	"strconv"
	"testing"
)

func TestResourceConnection(t *testing.T) {
	t.Parallel()
	db := database(t)
	old := event("thread", ":old-pane:"+strconv.Itoa(os.Getpid()), "SessionStart")
	old.Fields["agent"] = "codex"
	current := event("thread", "::"+strconv.Itoa(os.Getpid()), "SessionStart")
	current.Fields["agent"] = "codex"
	run(t, db, old)
	run(t, db, current)
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err = CheckConnection(t.Context(), tx, current, codex.Adapter{}); err != nil {
		t.Fatal(err)
	}
	if err = CheckConnection(t.Context(), tx, old, codex.Adapter{}); err == nil || err.Error() != "forbidden" {
		t.Fatalf("old connection: %v", err)
	}
}

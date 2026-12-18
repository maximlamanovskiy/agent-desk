package assignments

import (
	"context"
	"database/sql"
	"testing"

	"agent-desk/internal/contract"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
)

func database(t *testing.T, schema string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err = db.ExecContext(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	return db
}

func journal(t *testing.T) *sql.Tx {
	t.Helper()
	tx, err := database(t, Schema).BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	return tx
}

func command(actor, op string, fields ...string) contract.Command {
	f := map[string]string{"assignmentId": "a"}
	for i := 0; i < len(fields); i += 2 {
		f[fields[i]] = fields[i+1]
	}
	return contract.Command{Actor: actor, Op: op, Fields: f}
}

func create(id, worker, limit string) contract.Command {
	return command("d", "assign", "assignmentId", id, "taskId", "t", "task", "audit", "criterion", "report", "constraints", "local", "workerId", worker, "maxParallel", limit)
}

func run(t *testing.T, tx *sql.Tx, c contract.Command) contract.Result {
	t.Helper()
	result, err := Apply(t.Context(), tx, c)
	if err != nil {
		t.Fatalf("%s: %v", c.Op, err)
	}
	return result
}

func execute(ctx context.Context, db *sql.DB, c contract.Command) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = Apply(ctx, tx, c); err != nil {
		return err
	}
	return tx.Commit()
}

func onlyAssignment(t *testing.T, tx *sql.Tx, actor string) map[string]any {
	t.Helper()
	items := run(t, tx, command(actor, "assignments"))["assignments"].([]map[string]any)
	if len(items) != 1 {
		t.Fatal(items)
	}
	return items[0]
}

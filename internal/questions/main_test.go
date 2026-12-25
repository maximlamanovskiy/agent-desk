package questions

import (
	"agent-desk/internal/contract"
	"database/sql"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
	"testing"
)

type fields = map[string]string

type desk struct {
	*testing.T
	db *sql.DB
}

func open(t *testing.T, schema string) *sql.DB {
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
	if schema == Schema {
		schema += BlockingSchema
	}
	if _, err = db.ExecContext(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	return db
}

func (d desk) run(actor, op string, f fields) contract.Result {
	d.Helper()
	r, err := d.execute(contract.Command{Actor: actor, Op: op, Fields: f})
	if err != nil {
		d.Fatal(op, err)
	}
	return r
}

func (d desk) execute(c contract.Command) (contract.Result, error) {
	tx, err := d.db.BeginTx(d.Context(), nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	r, err := Apply(d.Context(), tx, c)
	if err != nil {
		return nil, err
	}
	return r, tx.Commit()
}

func (d desk) publish() string {
	d.Helper()
	return d.run("owner", "publish", fields{"topicKey": "release", "questionKey": "date", "text": "when?", "impact": "decision", "options": `["today","tomorrow"]`, "recommended": "today"})["questionId"].(string)
}

func (d desk) first(actor string) map[string]any {
	d.Helper()
	rows := d.run(actor, "questions", nil)["questions"].([]map[string]any)
	if len(rows) != 1 {
		d.Fatal("expected one question")
	}
	return rows[0]
}

func (d desk) reject(c contract.Command, code string) {
	d.Helper()
	_, err := d.execute(c)
	if err == nil || err.Error() != contract.Fail(code).Error() {
		d.Fatalf("want %s, got %v", code, err)
	}
}

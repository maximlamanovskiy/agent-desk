package messaging

import (
	"context"
	"database/sql"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
	"testing"
)

func TestInterruptedSend(t *testing.T) {
	t.Parallel()
	db, e := sql.Open("sqlite3", ":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := t.Context()
	if _, e = db.ExecContext(ctx, Schema+"INSERT INTO notices(id,target,subject,object,state) VALUES('m','a','answer','q','sending')"); e != nil {
		t.Fatal(e)
	}
	if e = Recover(ctx, db); e != nil {
		t.Fatal(e)
	}
	if sent, e := SendNext(ctx, db, unexpectedDelivery{t}); e != nil || sent {
		t.Fatal("unexpected repeat")
	}
	if s := readState(ctx, db); s != "uncertain" {
		t.Fatal(s)
	}
}
func readState(ctx context.Context, db *sql.DB) string {
	var state string
	if err := db.QueryRowContext(ctx, "SELECT state FROM notices WHERE id='m'").Scan(&state); err != nil {
		return "query failed"
	}
	return state
}

type unexpectedDelivery struct{ t *testing.T }

func (d unexpectedDelivery) Notify(context.Context, string, string) string {
	d.t.Fatal("retried interrupted delivery")
	return "failed"
}

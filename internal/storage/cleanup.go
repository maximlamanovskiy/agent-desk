package storage

import (
	"agent-desk/internal/contract"
	"context"
	"crypto/rand"
	"database/sql"
	"strconv"
	"time"
)

const Schema = `
CREATE TABLE IF NOT EXISTS telemetry(id INTEGER PRIMARY KEY AUTOINCREMENT, kind TEXT NOT NULL, created INTEGER NOT NULL DEFAULT (unixepoch()));
CREATE INDEX IF NOT EXISTS age ON telemetry(created);
CREATE TABLE IF NOT EXISTS retention(id INTEGER PRIMARY KEY CHECK(id=1),days INTEGER NOT NULL DEFAULT 0);
INSERT OR IGNORE INTO retention(id) VALUES(1);
CREATE TABLE IF NOT EXISTS previews(id TEXT PRIMARY KEY,cut INTEGER NOT NULL, amount INTEGER NOT NULL, last INTEGER NOT NULL, expires INTEGER NOT NULL);
`

func Record(ctx context.Context, tx *sql.Tx, kind string) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO telemetry(kind) VALUES(?)", kind)
	return err
}
func Apply(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if c.Actor != "user" {
		return nil, contract.Fail("forbidden")
	}
	if c.Op == "setLanguage" {
		return setLanguage(ctx, tx, c.Fields["language"])
	}
	if c.Op == "storage" {
		s, e := stats(ctx, tx, time.Now().Unix()+1)
		return contract.Result{"count": s.amount, "bytes": s.size, "dbBytes": s.total, "retentionDays": s.days}, e
	}
	if c.Op == "cleanup" {
		return remove(ctx, tx, c.Fields["previewId"])
	}
	return interval(ctx, tx, c)
}
func interval(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	days, e := strconv.Atoi(c.Fields["days"])
	if e != nil || days < 0 || days > 36500 {
		return nil, contract.Fail("invalid_request")
	}
	if c.Op == "retention" {
		_, e = tx.ExecContext(ctx, "UPDATE retention SET days=?", days)
		return contract.Result{"retentionDays": days}, e
	}
	if days == 0 {
		return nil, contract.Fail("invalid_request")
	}
	return preview(ctx, tx, time.Now().Unix()-int64(days)*86400)
}

type statistics struct{ amount, last, size, days, total int64 }

func stats(ctx context.Context, tx *sql.Tx, cut int64) (statistics, error) {
	var s statistics
	e := tx.QueryRowContext(ctx, `SELECT count(*),coalesce(max(id),0),coalesce(sum(length(cast(kind AS blob))+16),0),
 (SELECT days FROM retention),(SELECT page_count*page_size FROM pragma_page_count,pragma_page_size)
 FROM telemetry WHERE created<?`, cut).Scan(&s.amount, &s.last, &s.size, &s.days, &s.total)
	return s, e
}
func preview(ctx context.Context, tx *sql.Tx, cut int64) (contract.Result, error) {
	s, e := stats(ctx, tx, cut)
	if e != nil {
		return nil, e
	}
	id := rand.Text()
	_, e = tx.ExecContext(ctx, "INSERT INTO previews VALUES(?,?,?,?,unixepoch()+600)", id, cut, s.amount, s.last)
	return contract.Result{"previewId": id, "count": s.amount, "bytes": s.size, "dbBytes": s.total, "retentionDays": s.days}, e
}
func remove(ctx context.Context, tx *sql.Tx, id string) (contract.Result, error) {
	var cut, n, last int64
	if e := tx.QueryRowContext(ctx, "DELETE FROM previews WHERE id=? AND expires>unixepoch() RETURNING cut,amount,last", id).Scan(&cut, &n, &last); e != nil {
		return nil, contract.Fail("stale_revision")
	}
	s, e := stats(ctx, tx, cut)
	if e != nil {
		return nil, e
	}
	if s.amount != n || s.last != last {
		return nil, contract.Fail("stale_revision")
	}
	_, e = tx.ExecContext(ctx, "DELETE FROM telemetry WHERE created<?", cut)
	return contract.Result{"count": n, "bytes": s.size, "dbBytes": s.total}, e
}
func Maintain(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `DELETE FROM previews WHERE expires<=unixepoch();
 DELETE FROM telemetry WHERE created<(SELECT unixepoch()-days*86400 FROM retention WHERE days>0);`)
	return err
}

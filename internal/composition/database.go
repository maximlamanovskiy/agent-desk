package composition

import (
	"agent-desk/internal/assignments"
	"agent-desk/internal/messaging"
	"agent-desk/internal/questions"
	"agent-desk/internal/resources"
	"agent-desk/internal/sessions"
	"agent-desk/internal/storage"
	"context"
	"database/sql"
	"fmt"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
	"net/url"
	"os"
	"path/filepath"
)

const schema = `
CREATE TABLE IF NOT EXISTS requests(actor TEXT, key TEXT, digest BLOB NOT NULL,result TEXT NOT NULL, PRIMARY KEY(actor,key));
CREATE TABLE IF NOT EXISTS imports(id INTEGER PRIMARY KEY CHECK(id=1), created INTEGER DEFAULT(unixepoch()));
`

func Open(ctx context.Context, dir string) (*sql.DB, error) {
	path := filepath.Join(dir, "desk.sqlite3")
	f, e := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = f.Close(); e != nil {
		return nil, e
	}
	db, e := database(path, "rw")
	if e != nil {
		return nil, e
	}
	if e = migrate(ctx, db); e != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open schema: %w", e)
	}
	return db, nil
}
func database(path, mode string) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: path}
	db, e := sql.Open("sqlite3", u.String()+"?mode="+mode+"&_pragma=foreign_keys(1)&_pragma=busy_timeout(3000)")
	if e == nil {
		db.SetMaxOpenConns(1)
	}
	return db, e
}
func migrate(ctx context.Context, db *sql.DB) error {
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer func() { _ = tx.Rollback() }()
	var version int
	if e = tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); e != nil {
		return e
	}
	if version == 1 {
		if _, e = tx.ExecContext(ctx, sessions.Upgrade); e != nil {
			return e
		}
	}
	if version > 2 {
		return fmt.Errorf("unsupported schema %d", version)
	}
	for _, s := range []string{schema, assignments.Schema, questions.Schema, questions.BlockingSchema, messaging.Schema, sessions.Schema, sessions.GenerationIndex, sessions.TabSchema, storage.Schema, storage.LanguageSchema, resources.Schema, resources.ClaimsSchema, resources.ClaimIndex, resources.JobsSchema, "PRAGMA user_version=2"} {
		if _, e = tx.ExecContext(ctx, s); e != nil {
			return e
		}
	}
	return tx.Commit()
}

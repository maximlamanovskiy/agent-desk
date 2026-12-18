package composition

import (
	"agent-desk/internal/assignments"
	"agent-desk/internal/contract"
	"agent-desk/internal/messaging"
	"agent-desk/internal/questions"
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
)

func Import(ctx context.Context, db *sql.DB, source string) (contract.Result, error) {
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer func() { _ = tx.Rollback() }()
	if e = empty(ctx, tx); e != nil {
		return nil, e
	}
	result, e := copySources(ctx, tx, source)
	if e != nil {
		return nil, e
	}
	if e = questions.RestorePending(ctx, tx, func(r contract.Result) error { return messaging.Enqueue(ctx, tx, "answer", r) }); e != nil {
		return nil, e
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO imports(id) VALUES(1)")
	if e != nil {
		return nil, e
	}
	return result, tx.Commit()
}
func copySources(ctx context.Context, tx *sql.Tx, source string) (contract.Result, error) {
	result := contract.Result{}
	for _, part := range []struct {
		name string
		copy func(context.Context, *sql.Tx, *sql.DB) error
	}{{"questions", questions.Import}, {"assignments", assignments.Import}} {
		old, err := database(filepath.Join(source, part.name+".sqlite3"), "ro")
		if err != nil {
			return nil, err
		}
		defer old.Close()
		if err = part.copy(ctx, tx, old); err != nil {
			return nil, fmt.Errorf("import %s: %w", part.name, err)
		}
		if err = counts(ctx, tx, old, part.name, result); err != nil {
			return nil, err
		}
	}
	return result, nil
}
func empty(ctx context.Context, tx *sql.Tx) error {
	var used bool
	e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM requests UNION ALL SELECT 1 FROM imports)").Scan(&used)
	if e != nil {
		return e
	}
	if used {
		return contract.Fail("profile_not_empty")
	}
	return nil
}
func counts(ctx context.Context, tx *sql.Tx, old *sql.DB, part string, result contract.Result) error {
	var e error
	if part == "assignments" {
		e = assignments.ImportSummary(ctx, tx, result)
	} else {
		e = questions.ImportSummary(ctx, tx, result)
	}
	if e != nil {
		return e
	}
	tables := []string{"topics", "questions", "drafts", "messages", "decisions"}
	if part == "assignments" {
		tables = []string{"assignments", "reports"}
	}
	for _, name := range tables {
		var count int
		if err := old.QueryRowContext(ctx, "SELECT count(*) FROM "+name).Scan(&count); err != nil {
			return err
		}
		if count != result[name] {
			return fmt.Errorf("count mismatch: %s", name)
		}
	}
	return nil
}

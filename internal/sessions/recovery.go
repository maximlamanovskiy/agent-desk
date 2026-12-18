package sessions

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
)

var terminalSession = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func Recover(ctx context.Context, db *sql.DB) error {
	_, e := db.ExecContext(ctx, "UPDATE desk_launches SET detail='uncertain' WHERE detail='starting'")
	return e
}
func CancelQueued(ctx context.Context, tx *sql.Tx, id string) (bool, error) {
	r, e := tx.ExecContext(ctx, "UPDATE desk_launches SET detail='failed',reconciled=1 WHERE assignment=? AND detail='reserved'", id)
	if e != nil {
		return false, e
	}
	n, e := r.RowsAffected()
	return n == 1, e
}
func Connected(ctx context.Context, tx *sql.Tx, id string) error {
	var active bool
	err := tx.QueryRowContext(ctx, "SELECT state!='offline' FROM desk_connections WHERE agent='codex' AND thread=? ORDER BY generation DESC LIMIT 1", id).Scan(&active)
	if err == sql.ErrNoRows || !active {
		return contract.Fail("forbidden")
	}
	return err
}
func reconcile(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if c.Actor != "user" {
		return nil, contract.Fail("forbidden")
	}
	f := c.Fields
	state, terminal := "failed", ""
	switch f["outcome"] {
	case "found":
		terminal = f["terminalSession"]
		if !terminalSession.MatchString(terminal) {
			return nil, contract.Fail("invalid_request")
		}
		state = "awaiting"
	case "absent":
	default:
		return nil, contract.Fail("invalid_request")
	}
	r, e := tx.ExecContext(ctx, "UPDATE desk_launches SET detail=?,terminal_session=? WHERE id=? AND detail IN ('uncertain','awaiting') AND thread IS NULL", state, terminal, f["operationId"])
	if e != nil {
		return nil, e
	}
	n, e := r.RowsAffected()
	if n == 0 {
		return nil, contract.Fail("invalid_transition")
	}
	return contract.Result{"operationId": f["operationId"], "reconciled": true}, e
}
func saveProof(l launch) error {
	file := filepath.Join(os.Getenv("AGENT_DESK_PROFILE"), "launch-"+l.id)
	out, e := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = out.WriteString(l.proof)
	closeErr := out.Close()
	if e != nil {
		return e
	}
	return closeErr
}

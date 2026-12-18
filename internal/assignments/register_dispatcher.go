package assignments

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
	"strings"
)

func RegisterDispatcher(ctx context.Context, tx *sql.Tx, id string) error {
	if strings.TrimSpace(id) == "" || id == "user" {
		return contract.Fail("invalid_request")
	}
	busy, err := exists(ctx, tx, `SELECT EXISTS(SELECT 1 FROM assignment_latest WHERE active AND ?1 IN (worker,successor)
 UNION ALL SELECT 1 FROM assignment_pins WHERE worker=?1)`, id)
	if err != nil {
		return err
	}
	if busy {
		return contract.Fail("forbidden")
	}
	_, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO dispatchers VALUES (?)", id)
	return err
}

func checkRoles(ctx context.Context, tx *sql.Tx, dispatcher, worker string) error {
	ok, err := exists(ctx, tx, `SELECT EXISTS(SELECT 1 FROM dispatchers WHERE id=?1)
 AND NOT EXISTS(SELECT 1 FROM dispatchers WHERE id=?2)
 AND NOT EXISTS(SELECT 1 FROM assignment_pins WHERE worker=?2 AND dispatcher<>?1)`, dispatcher, worker)
	if err != nil {
		return err
	}
	if !ok || worker == "user" {
		return contract.Fail("forbidden")
	}
	return nil
}

func link(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if c.Actor != "user" {
		return nil, contract.Fail("forbidden")
	}
	f := c.Fields
	if !required(f, "dispatcherId", "workerId") {
		return nil, contract.Fail("invalid_request")
	}
	d, w := f["dispatcherId"], f["workerId"]
	if err := checkRoles(ctx, tx, d, w); err != nil {
		return nil, err
	}
	busy, err := exists(ctx, tx, `SELECT EXISTS(SELECT 1 FROM assignment_latest WHERE active AND ? IN (worker,successor) AND dispatcher<>?)`, w, d)
	if err != nil {
		return nil, err
	}
	if busy {
		return nil, contract.Fail("forbidden")
	}
	return setLink(ctx, tx, c)
}

func setLink(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	f := c.Fields
	d, w := f["dispatcherId"], f["workerId"]
	var err error
	result := contract.Result{"workerId": w, "dispatcherId": d}
	switch {
	case c.Op == "detach":
		_, err = tx.ExecContext(ctx, "DELETE FROM assignment_pins WHERE worker=? AND dispatcher=?", w, d)
	case c.Op == "pin" || f["mode"] == "pinned":
		_, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO assignment_pins VALUES(?,?)", w, d)
	case f["mode"] == "once" && required(f, "assignmentId"):
		_, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO assignment_grants VALUES(?,?,?)", w, d, f["assignmentId"])
	default:
		return nil, contract.Fail("invalid_request")
	}
	return result, err
}

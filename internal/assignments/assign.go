package assignments

import (
	"agent-desk/internal/assignments/models"
	"agent-desk/internal/contract"
	"context"
	"database/sql"
	"strconv"
)

func assign(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	f := c.Fields
	if !required(f, "assignmentId", "taskId", "task", "criterion", "constraints") {
		return nil, contract.Fail("invalid_request")
	}
	a := models.Assignment{TermsVersion: 1, ID: f["assignmentId"], TaskID: f["taskId"], Worker: f["workerId"], Title: f["title"], Task: f["task"], Criterion: f["criterion"], Constraints: f["constraints"], Actor: c.Actor, Dispatcher: c.Actor, Stage: reserved}
	if err := checkRoles(ctx, tx, a.Dispatcher, a.Worker); err != nil {
		return nil, err
	}
	if err := setDue(&a, f["due"]); err != nil {
		return nil, err
	}
	if err := reserve(ctx, tx, c); err != nil {
		return nil, err
	}
	if a.Worker != "" {
		if err := claim(ctx, tx, a); err != nil {
			return nil, err
		}
		a.Stage = prepared
	}
	return save(ctx, tx, a, a.Worker)
}

func reserve(ctx context.Context, tx *sql.Tx, c contract.Command) error {
	id, limit := c.Fields["taskId"], c.Fields["maxParallel"]
	var quota int
	if limit != "" {
		value, err := strconv.Atoi(limit)
		if err != nil || value < 1 {
			return contract.Fail("invalid_request")
		}
		quota = value
	}
	if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO assignment_tasks VALUES(?,?,?)", id, c.Actor, quota); err != nil {
		return err
	}
	available, err := exists(ctx, tx, `SELECT EXISTS(SELECT 1 FROM assignment_tasks WHERE id=?1 AND dispatcher=?2
 AND (?3=0 OR quota=?3)
)
 AND NOT EXISTS(SELECT 1 FROM assignment_latest WHERE id=?4)`, id, c.Actor, quota, c.Fields["assignmentId"])
	if err != nil {
		return err
	}
	if !available {
		return contract.Fail("invalid_transition")
	}
	return capacity(ctx, tx, id)
}
func capacity(ctx context.Context, tx *sql.Tx, id string) error {
	full, err := exists(ctx, tx, "SELECT EXISTS(SELECT 1 FROM assignment_tasks WHERE id=?1 AND quota>0 AND quota<=(SELECT count(*) FROM assignment_latest WHERE active AND task=?1))", id)
	if err != nil {
		return err
	}
	if full {
		return contract.Fail("capacity_reached")
	}
	return nil
}

func claim(ctx context.Context, tx *sql.Tx, a models.Assignment) error {
	if err := checkRoles(ctx, tx, a.Dispatcher, a.Worker); err != nil {
		return err
	}
	allowed, err := exists(ctx, tx, `SELECT NOT EXISTS(SELECT 1 FROM assignment_latest WHERE active AND ?1 IN (worker,successor))
 AND (?4 OR EXISTS(SELECT 1 FROM assignment_pins WHERE worker=?1 AND dispatcher=?2
 UNION ALL SELECT 1 FROM assignment_grants WHERE worker=?1 AND dispatcher=?2 AND id=?3))`, a.Worker, a.Dispatcher, a.ID, a.CreatedWorker)
	if err != nil {
		return err
	}
	if !allowed {
		return contract.Fail("forbidden")
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM assignment_grants WHERE worker=? AND dispatcher=? AND id=?", a.Worker, a.Dispatcher, a.ID)
	return err
}

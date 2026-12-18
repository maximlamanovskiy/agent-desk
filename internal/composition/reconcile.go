package composition

import (
	"agent-desk/internal/assignments"
	"agent-desk/internal/messaging"
	"agent-desk/internal/sessions"
	"context"
	"database/sql"
)

func (d *Desk) Reconcile(ctx context.Context, db *sql.DB) (bool, error) {
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return false, e
	}
	defer func() { _ = tx.Rollback() }()
	r, e := d.Runtime.Adopt(ctx, tx)
	if e != nil {
		return false, e
	}
	if r != nil {
		return d.adopt(ctx, tx, r)
	}
	c, e := sessions.RecoverClaim(ctx, tx)
	if e != nil {
		return false, e
	}
	if c.Actor != "" {
		if _, e = d.observe(ctx, tx, c); e != nil {
			return false, e
		}
		return true, tx.Commit()
	}
	return reconcileFailure(ctx, tx)
}
func reconcileFailure(ctx context.Context, tx *sql.Tx) (bool, error) {
	id, e := sessions.FailedWorker(ctx, tx)
	if e != nil || id == "" {
		return false, e
	}
	r, e := assignments.BindWorker(ctx, tx, id, "")
	if e != nil {
		return false, e
	}
	if e = messaging.Enqueue(ctx, tx, "failed", r); e != nil {
		return false, e
	}
	return true, tx.Commit()
}

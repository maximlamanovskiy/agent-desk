package composition

import (
	"agent-desk/internal/assignments"
	"agent-desk/internal/contract"
	"agent-desk/internal/messaging"
	"context"
	"database/sql"
)

func (d *Desk) LaunchNext(ctx context.Context) error {
	changed, err := d.Runtime.LaunchNext(ctx, d.DB)
	if changed && d.Refresh != nil {
		d.Refresh()
	}
	return err
}
func (d *Desk) adopt(ctx context.Context, tx *sql.Tx, r contract.Result) (bool, error) {
	id := r["sessionId"].(string)
	var e error
	if a, _ := r["bindAssignment"].(string); a != "" {
		r, e = assignments.BindWorker(ctx, tx, a, id)
	} else {
		e = assignments.RegisterDispatcher(ctx, tx, id)
	}
	if e != nil {
		return false, e
	}
	if e = messaging.Enqueue(ctx, tx, "assign", r); e != nil {
		return false, e
	}
	return true, tx.Commit()
}
func (d *Desk) focus(ctx context.Context, c contract.Command) (contract.Result, error) {
	if d.ReadOnly || c.Actor != "user" {
		return nil, contract.Fail("forbidden")
	}
	err := d.Runtime.Focus(ctx, d.DB, c.Fields["sessionId"])
	if err != nil {
		return nil, err
	}
	return contract.Result{"ok": true}, nil
}

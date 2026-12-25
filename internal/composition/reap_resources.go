package composition

import (
	"agent-desk/internal/resources"
	"agent-desk/internal/sessions"
	"context"
)

func (d *Desk) ReapResources(ctx context.Context) error {
	tx, err := d.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	open, err := sessions.OpenGenerations(ctx, tx)
	if err != nil {
		return err
	}
	scope := resources.Scope{Profile: d.Profile, Open: open}
	if err = scope.Reap(ctx, tx); err != nil {
		return err
	}
	if err = resources.Prune(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

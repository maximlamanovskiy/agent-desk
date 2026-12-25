package resources

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
)

func CheckHold(ctx context.Context, tx *sql.Tx, c contract.Command, generation int64) error {
	var active bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM resource_claims WHERE id=? AND owner=? AND generation=? AND kind='manual')", c.Fields["hold"], c.Actor, generation).Scan(&active)
	if err != nil {
		return err
	}
	if !active {
		return contract.Fail("stale_revision")
	}
	return nil
}

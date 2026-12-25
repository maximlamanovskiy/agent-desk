package resources

import (
	"context"
	"database/sql"
)

func Prune(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM resource_jobs WHERE started < unixepoch()-86400 AND NOT EXISTS (SELECT 1 FROM resource_claims WHERE id=job)")
	return err
}

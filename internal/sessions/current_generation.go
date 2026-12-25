package sessions

import (
	"context"
	"database/sql"
)

func CurrentGeneration(ctx context.Context, tx *sql.Tx, thread string) (int64, error) {
	var generation int64
	err := tx.QueryRowContext(ctx, `SELECT CASE WHEN state='offline' THEN 0 ELSE generation END FROM desk_connections
 WHERE thread=? ORDER BY generation DESC LIMIT 1`, thread).Scan(&generation)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return generation, err
}

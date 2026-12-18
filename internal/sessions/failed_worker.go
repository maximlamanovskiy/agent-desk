package sessions

import (
	"context"
	"database/sql"
)

func FailedWorker(ctx context.Context, tx *sql.Tx) (string, error) {
	var assignment string
	err := tx.QueryRowContext(ctx, `UPDATE desk_launches SET reconciled=1
 WHERE rowid=(SELECT min(rowid) FROM desk_launches WHERE detail='failed' AND assignment IS NOT NULL AND reconciled=0)
 RETURNING assignment`).Scan(&assignment)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return assignment, err
}

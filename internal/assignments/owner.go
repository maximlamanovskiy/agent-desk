package assignments

import (
	"context"
	"database/sql"
)

func Owner(ctx context.Context, tx *sql.Tx, worker string) (string, error) {
	var dispatcher string
	err := tx.QueryRowContext(ctx, `SELECT dispatcher FROM assignment_latest WHERE active AND ?1 IN (worker,successor) AND ?1<>''
 UNION ALL SELECT dispatcher FROM assignment_pins WHERE worker=?1 LIMIT 1`, worker).Scan(&dispatcher)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return dispatcher, err
}

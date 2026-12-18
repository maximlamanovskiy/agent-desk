package assignments

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
)

func ImportSummary(ctx context.Context, tx *sql.Tx, result contract.Result) error {
	tables := map[string]string{"assignments": "assignment_latest", "reports": "assignment_reports"}
	for name, table := range tables {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil {
			return err
		}
		result[name] = count
	}
	return nil
}

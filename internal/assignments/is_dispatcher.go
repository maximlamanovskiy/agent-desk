package assignments

import (
	"context"
	"database/sql"
)

func IsDispatcher(ctx context.Context, tx *sql.Tx, id string) (bool, error) {
	return exists(ctx, tx, "SELECT EXISTS(SELECT 1 FROM dispatchers WHERE id=?)", id)
}

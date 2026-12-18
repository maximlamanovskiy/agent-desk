package assignments

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
)

func CancelReserved(ctx context.Context, tx *sql.Tx, id string) (contract.Result, error) {
	a, e := read(ctx, tx, id)
	if e != nil {
		return nil, e
	}
	if a.Stage != cancelling || a.Worker != "" {
		return nil, contract.Fail("invalid_transition")
	}
	a.Stage = cancelled
	return save(ctx, tx, a, a.Dispatcher)
}

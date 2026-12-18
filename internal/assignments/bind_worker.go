package assignments

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
)

func BindWorker(ctx context.Context, tx *sql.Tx, assignmentID, workerID string) (contract.Result, error) {
	a, err := read(ctx, tx, assignmentID)
	if err != nil {
		return nil, err
	}
	if a.Worker != "" || a.Stage != reserved && a.Stage != cancelling {
		return nil, contract.Fail("invalid_transition")
	}
	a.Actor = "system"
	if workerID == "" {
		a.Stage = failed
		return save(ctx, tx, a, a.Dispatcher)
	}
	a.Worker, a.CreatedWorker = workerID, true
	if err := claim(ctx, tx, a); err != nil {
		return nil, err
	}
	if a.Stage == reserved {
		a.Stage = prepared
	}
	return save(ctx, tx, a, a.Worker)
}

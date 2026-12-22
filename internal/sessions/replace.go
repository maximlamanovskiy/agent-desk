package sessions

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
)

func (rt Runtime) Replace(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	_, err := tx.ExecContext(ctx, "UPDATE desk_launches SET assignment=NULL WHERE assignment=? AND owner=? AND detail='connected'", c.Fields["assignmentId"], c.Actor)
	if err != nil {
		return nil, err
	}
	return rt.Reserve(ctx, tx, c)
}

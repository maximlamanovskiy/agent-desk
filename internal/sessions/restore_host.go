package sessions

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
)

func (rt Runtime) restoreHost(ctx context.Context, tx *sql.Tx, c contract.Command) error {
	f := c.Fields
	kind := f["host"]
	if kind == "" {
		err := tx.QueryRowContext(ctx, "SELECT mode FROM desk_launches WHERE thread=?", c.Actor).Scan(&kind)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
	}
	e, err := rt.Find(kind)
	if err == nil && e.Direct {
		f["host"], f["hostRef"] = kind, c.Actor
	}
	return nil
}

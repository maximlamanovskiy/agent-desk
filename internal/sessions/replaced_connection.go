package sessions

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
	"time"
)

func (rt Runtime) replacedConnection(ctx context.Context, tx *sql.Tx, c contract.Command) error {
	probe, ok := rt.Agent.(interface{ Replaced(string, time.Time) bool })
	if !ok || c.Fields["event"] == "SessionEnd" {
		return nil
	}
	conn := c.Fields["connectionId"]
	var seen string
	err := tx.QueryRowContext(ctx, `SELECT seen FROM desk_connections
 WHERE thread=?1 AND connection=?2 AND state!='offline'
 AND generation=(SELECT max(generation) FROM desk_connections WHERE thread=?1)`, c.Actor, conn).Scan(&seen)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	stamp, _ := time.Parse(time.RFC3339Nano, seen)
	if !probe.Replaced(conn, stamp) {
		return nil
	}
	if _, err = tx.ExecContext(ctx, "UPDATE desk_connections SET state='offline' WHERE thread=? AND connection=?", c.Actor, conn); err != nil {
		return err
	}
	return start(ctx, tx, c)
}

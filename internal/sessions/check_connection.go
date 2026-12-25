package sessions

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
	"time"
)

func CheckConnection(ctx context.Context, tx *sql.Tx, c contract.Command, agent connectionProbe) error {
	var current, stamp string
	err := tx.QueryRowContext(ctx, `SELECT connection,seen FROM desk_connections
 WHERE agent=? AND thread=? AND state!='offline'
 AND generation=(SELECT max(generation) FROM desk_connections WHERE thread=?)`, agent.ID(), c.Actor, c.Actor).Scan(&current, &stamp)
	if err == sql.ErrNoRows {
		return contract.Fail("forbidden")
	}
	if err != nil {
		return err
	}
	seen, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil || c.Fields["connectionId"] != current || agent.Disconnected(current, seen) {
		return contract.Fail("forbidden")
	}
	return nil
}

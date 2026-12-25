package composition

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/sessions"
	"context"
	"database/sql"
	"time"
)

func (d *Desk) checkResourceConnection(ctx context.Context, tx *sql.Tx, c contract.Command) error {
	if d.Runtime.Agent == nil {
		return sessions.Connected(ctx, tx, c.Actor)
	}
	agent, ok := d.Runtime.Agent.(interface {
		ID() string
		Disconnected(string, time.Time) bool
	})
	if !ok {
		return contract.Fail("forbidden")
	}
	if err := sessions.CheckConnection(ctx, tx, c, agent); err != nil {
		return err
	}
	delete(c.Fields, "connectionId")
	return nil
}

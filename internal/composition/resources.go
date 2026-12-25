package composition

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/questions"
	"agent-desk/internal/resources"
	"agent-desk/internal/sessions"
	"context"
	"database/sql"
)

func (d *Desk) resource(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if c.Op == "resources" {
		return d.catalog(ctx, tx, c)
	}
	scope := resources.Scope{Profile: d.Profile, Open: map[string]int64{}, Lookup: sessions.CurrentGeneration}
	if c.Op == "resourceRun" || c.Op == "acquireResource" {
		gen, err := sessions.CurrentGeneration(ctx, tx, c.Actor)
		if err != nil {
			return nil, err
		}
		scope.Open[c.Actor] = gen
	}
	return scope.Apply(ctx, tx, c)
}

func (d *Desk) catalog(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	open, err := sessions.OpenGenerations(ctx, tx)
	if err != nil {
		return nil, err
	}
	scope := resources.Scope{Profile: d.Profile, Open: open}
	blocked, err := questions.Blocked(ctx, tx)
	if err != nil {
		return nil, err
	}
	scope.Idle, err = sessions.IdleThreads(ctx, tx, blocked)
	if err != nil {
		return nil, err
	}
	result, err := scope.Apply(ctx, tx, c)
	if err == nil {
		result["notificationEnabled"] = d.Runtime.Agent != nil && d.Runtime.Agent.Enabled()
	}
	return result, err
}

func checkReplay(ctx context.Context, tx *sql.Tx, c contract.Command, result contract.Result) error {
	hold, ok := result["hold"].(string)
	if c.Op != "acquireResource" || !ok {
		return nil
	}
	generation, err := sessions.CurrentGeneration(ctx, tx, c.Actor)
	if err != nil {
		return err
	}
	c.Fields = map[string]string{"hold": hold}
	return resources.CheckHold(ctx, tx, c, generation)
}

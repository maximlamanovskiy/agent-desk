package sessions

import (
	"agent-desk/internal/host"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
)

type launch struct {
	host.Launch
	proof string
}

func (rt Runtime) LaunchNext(ctx context.Context, db *sql.DB) (bool, error) {
	for _, e := range rt.Entries {
		worked, err := rt.launchNext(ctx, db, e)
		if worked || err != nil {
			return worked, err
		}
	}
	return false, nil
}
func (rt Runtime) launchNext(ctx context.Context, db *sql.DB, e host.Entry) (bool, error) {
	var l launch
	err := db.QueryRowContext(ctx, `UPDATE desk_launches SET detail='starting',proof=CASE WHEN ?3 THEN id ELSE ?2 END
 WHERE rowid=(SELECT min(rowid) FROM desk_launches WHERE detail='reserved' AND mode=?1)
 RETURNING id,proof,cwd,name,assignment IS NULL,coalesce((SELECT target FROM desk_routes WHERE kind='launch' AND id=desk_launches.id),'')`, e.ID, rand.Text(), e.Simulation).Scan(&l.ID, &l.proof, &l.CWD, &l.Name, &l.Dispatcher, &l.Target)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	l.OnThread = func(ctx context.Context, id string) error { return rt.BindThread(ctx, db, l.ID, id) }
	receipt, err := rt.start(ctx, e, l)
	status := "awaiting"
	if e.Direct {
		status = "ready"
	}
	if err != nil {
		status = "uncertain"
	}
	if errors.Is(err, host.ErrNotStarted) {
		status = "failed"
	}
	_, writeErr := db.ExecContext(ctx, `UPDATE desk_launches SET detail=?,host_ref=? WHERE id=? AND detail IN ('starting','bound')`, status, receipt.Reference, l.ID)
	return true, errors.Join(err, writeErr)
}
func (rt Runtime) start(ctx context.Context, e host.Entry, l launch) (host.Receipt, error) {
	if !e.Simulation {
		if !permitted(l.CWD) || rt.Agent.ValidateProfile() != nil {
			return host.Receipt{}, host.ErrNotStarted
		}
		l.Prompt = rt.Agent.Prompt(l.Dispatcher)
		if !e.Direct && saveProof(l) != nil {
			return host.Receipt{}, host.ErrNotStarted
		}
	}
	return e.Launch(ctx, l.Launch)
}

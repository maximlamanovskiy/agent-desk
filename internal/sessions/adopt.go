package sessions

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
)

func (rt Runtime) BindThread(ctx context.Context, db *sql.DB, op, id string) error {
	var mode string
	if err := db.QueryRowContext(ctx, "SELECT mode FROM desk_launches WHERE id=?", op).Scan(&mode); err != nil {
		return err
	}
	e, err := rt.Find(mode)
	if err != nil || !e.Direct || e.ValidateReference(id) != nil {
		return contract.Fail("invalid_transition")
	}
	r, err := db.ExecContext(ctx, "UPDATE desk_launches SET thread=?1,host_ref=?1,detail='bound' WHERE id=?2 AND thread IS NULL AND detail='starting' AND NOT EXISTS(SELECT 1 FROM desk_connections WHERE thread=?1)", id, op)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if n == 0 {
		return contract.Fail("invalid_transition")
	}
	return err
}
func (rt Runtime) Adopt(ctx context.Context, tx *sql.Tx) (contract.Result, error) {
	var mode, cwd, assignment, op, id string
	err := tx.QueryRowContext(ctx, `UPDATE desk_launches SET detail='connected' WHERE rowid=(SELECT min(rowid) FROM desk_launches WHERE detail='ready' AND thread IS NOT NULL)
 RETURNING mode,cwd,coalesce(assignment,''),id,thread`).Scan(&mode, &cwd, &assignment, &op, &id)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err = linkDirect(ctx, tx, contract.Command{Actor: id, Fields: map[string]string{"agent": rt.Agent.ID(), "cwd": cwd, "host": mode, "hostRef": id, "connectionId": "launch:" + op}}); err != nil {
		return nil, err
	}
	r := contract.Result{"sessionId": id}
	if assignment == "" {
		r["registerDispatcher"] = id
		return r, inheritRoute(ctx, tx, id)
	}
	r["bindAssignment"] = assignment
	return r, nil
}
func linkDirect(ctx context.Context, tx *sql.Tx, c contract.Command) error {
	r, err := tx.ExecContext(ctx, `UPDATE desk_connections SET host_type=?,host_ref=? WHERE thread=? AND generation=(SELECT max(generation) FROM desk_connections WHERE thread=?) AND (coalesce(host_type,'')='' OR (host_type=?1 AND host_ref=?2)) AND state!='offline'`, c.Fields["host"], c.Actor, c.Actor, c.Actor)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil || n > 0 {
		return err
	}
	var known bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM desk_connections WHERE thread=?)", c.Actor).Scan(&known); err != nil {
		return err
	}
	if known {
		return contract.Fail("invalid_transition")
	}
	return start(ctx, tx, c)
}

func reviewDirect(ctx context.Context, tx *sql.Tx, f map[string]string) (contract.Result, error) {
	state := "failed"
	if f["outcome"] == "started" {
		state = "ready"
	}
	r, e := tx.ExecContext(ctx, "UPDATE desk_launches SET detail=? WHERE id=? AND thread=? AND detail='uncertain' AND thread IS NOT NULL", state, f["operationId"], f["reference"])
	if e != nil {
		return nil, e
	}
	n, e := r.RowsAffected()
	if n != 1 {
		return nil, contract.Fail("invalid_transition")
	}
	return contract.Result{"reconciled": true}, e
}

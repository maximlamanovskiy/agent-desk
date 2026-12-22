package sessions

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
)

func newLaunchThread(ctx context.Context, tx *sql.Tx, c contract.Command) (bool, error) {
	if c.Fields["launchId"] == "" {
		return false, nil
	}
	var fresh bool
	err := tx.QueryRowContext(ctx, "SELECT NOT EXISTS(SELECT 1 FROM desk_connections WHERE thread=?)", c.Actor).Scan(&fresh)
	return fresh, err
}

func rememberProof(ctx context.Context, tx *sql.Tx, c contract.Command) error {
	_, e := tx.ExecContext(ctx, `INSERT OR IGNORE INTO launch_evidence(operation,thread,host_ref,surface)
 SELECT l.id,c.thread,c.host_ref,c.surface FROM desk_launches l JOIN desk_connections c
 ON c.thread=?1 AND c.connection=?2 AND c.generation=1
 WHERE l.proof=?3 AND l.detail IN ('starting','uncertain','awaiting')
 AND (l.mode='dry' OR (l.mode=c.host_type AND c.surface<>'' AND c.host_ref<>''))`, c.Actor, c.Fields["connectionId"], c.Fields["launchId"])
	return e
}
func RecoverClaim(ctx context.Context, tx *sql.Tx) (contract.Command, error) {
	var id, proof, terminal, surface string
	e := tx.QueryRowContext(ctx, `SELECT e.thread,l.proof,e.host_ref,e.surface
 FROM desk_launches l JOIN launch_evidence e ON e.operation=l.id
 WHERE l.detail='awaiting' AND l.host_ref=e.host_ref AND e.surface<>'' AND l.thread IS NULL LIMIT 1`).Scan(&id, &proof, &terminal, &surface)
	if e == sql.ErrNoRows {
		return contract.Command{}, nil
	}
	return contract.Command{Op: "recoverClaim", Actor: id, Fields: map[string]string{"launchId": proof, "hostRef": terminal, "surface": surface}}, e
}

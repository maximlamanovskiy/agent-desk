package sessions

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
)

func rememberProof(ctx context.Context, tx *sql.Tx, c contract.Command) error {
	_, e := tx.ExecContext(ctx, `INSERT OR IGNORE INTO launch_evidence(operation,thread,terminal,pane)
 SELECT l.id,c.thread,c.terminal_session,c.pane FROM desk_launches l JOIN desk_connections c
 ON c.thread=?1 AND c.connection=?2 AND c.generation=1
 WHERE l.proof=?3 AND l.detail IN ('starting','uncertain','awaiting')
 AND (l.mode='dry' OR (c.pane<>'' AND c.terminal_session<>''))`, c.Actor, c.Fields["connectionId"], c.Fields["launchId"])
	return e
}
func RecoverClaim(ctx context.Context, tx *sql.Tx) (contract.Command, error) {
	var id, proof, terminal, pane string
	e := tx.QueryRowContext(ctx, `SELECT e.thread,l.proof,e.terminal,e.pane
 FROM desk_launches l JOIN launch_evidence e ON e.operation=l.id
 WHERE l.detail='awaiting' AND l.terminal_session=e.terminal AND e.pane<>'' AND l.thread IS NULL LIMIT 1`).Scan(&id, &proof, &terminal, &pane)
	if e == sql.ErrNoRows {
		return contract.Command{}, nil
	}
	return contract.Command{Op: "recoverClaim", Actor: id, Fields: map[string]string{"launchId": proof, "terminalSession": terminal, "paneId": pane}}, e
}

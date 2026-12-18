package sessions

import (
	"context"
	"database/sql"
	"time"

	"agent-desk/internal/contract"
)

func observe(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	f := c.Fields
	if invalidConnection(c) {
		return nil, contract.Fail("invalid_request")
	}
	state := map[string]string{"SessionStart": "connected", "UserPromptSubmit": "working", "Stop": "idle", "SessionEnd": "offline"}[f["event"]]
	if state == "" {
		return nil, contract.Fail("invalid_request")
	}
	result := contract.Result{"sessionId": c.Actor}
	if err := ensureConnection(ctx, tx, c); err != nil {
		return nil, err
	}
	changed, err := refresh(ctx, tx, c, state)
	if err != nil {
		return nil, err
	}
	if !changed || !canRegister(f, state) {
		return result, nil
	}
	if err = rememberProof(ctx, tx, c); err != nil {
		return nil, err
	}
	return register(ctx, tx, c)
}

func start(ctx context.Context, tx *sql.Tx, c contract.Command) error {
	f := c.Fields
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO desk_connections
 (agent,thread,connection,generation,cwd,terminal,terminal_session,pane,state,seen,turn)
 VALUES('codex',?1,?2,(SELECT coalesce(max(generation),0)+1 FROM desk_connections WHERE agent='codex' AND thread=?1),
 ?3,?4,?5,?6,'connected',?7,?8)
 ON CONFLICT(agent,thread,connection) DO UPDATE SET
 generation=excluded.generation,cwd=excluded.cwd,terminal=excluded.terminal,
 terminal_session=excluded.terminal_session,pane=excluded.pane,state='connected',seen=excluded.seen,turn=excluded.turn
 WHERE desk_connections.state='offline' AND desk_connections.generation=excluded.generation-1`, c.Actor, f["connectionId"], f["cwd"], f["terminal"], f["terminalSession"], f["paneId"], time.Now().UTC().Format(time.RFC3339Nano), f["turnId"])
	return err
}

func refresh(ctx context.Context, tx *sql.Tx, c contract.Command, state string) (bool, error) {
	f := c.Fields
	result, err := tx.ExecContext(ctx, `UPDATE desk_connections
 SET state=?1,seen=?2,turn=coalesce(nullif(?3,''),turn),new_work=max(new_work,?1='working')
 WHERE agent='codex' AND thread=?4 AND connection=?5
 AND generation=(SELECT max(generation) FROM desk_connections WHERE agent='codex' AND thread=?4)
 AND state<>'offline'
 AND (?1<>'idle' OR turn='' OR ?3='' OR turn=?3)
 AND (?1<>'connected' OR state='connected')`, state, time.Now().UTC().Format(time.RFC3339Nano), f["turnId"], c.Actor, f["connectionId"])
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

func register(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	result := contract.Result{"sessionId": c.Actor}
	f := c.Fields
	var assignment string
	err := tx.QueryRowContext(ctx, `UPDATE desk_launches SET detail='connected',thread=?1
 WHERE proof=?2 AND (detail='awaiting' OR (detail='uncertain' AND terminal_session<>'')) AND thread IS NULL
 AND (terminal_session='' OR terminal_session=?3 AND ?4<>'')
 AND EXISTS(SELECT 1 FROM launch_evidence e WHERE e.operation=desk_launches.id AND e.thread=?1 AND e.terminal=?3 AND e.pane=?4)
 RETURNING coalesce(assignment,'')`, c.Actor, f["launchId"], f["terminalSession"], f["paneId"]).Scan(&assignment)
	if err == sql.ErrNoRows {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	if assignment == "" {
		if err = inheritWindow(ctx, tx, c.Actor); err != nil {
			return nil, err
		}
		result["registerDispatcher"] = c.Actor
	} else {
		result["bindAssignment"] = assignment
	}
	return result, nil
}

func invalidConnection(c contract.Command) bool {
	return c.Actor == "" || c.Actor == "user" || c.Fields["connectionId"] == "" || c.Fields["agent"] != "" && c.Fields["agent"] != "codex"
}

func canRegister(f map[string]string, state string) bool {
	return f["launchId"] != "" && state != "offline"
}

func ensureConnection(ctx context.Context, tx *sql.Tx, c contract.Command) error {
	switch c.Fields["event"] {
	case "SessionStart":
		return start(ctx, tx, c)
	case "UserPromptSubmit", "Stop":
		var known bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM desk_connections WHERE agent='codex' AND thread=?1 AND connection=?2)
 OR coalesce((SELECT state!='offline' FROM desk_connections WHERE agent='codex' AND thread=?1 ORDER BY generation DESC LIMIT 1),0)`, c.Actor, c.Fields["connectionId"]).Scan(&known); err != nil {
			return err
		}
		if !known {
			return start(ctx, tx, c)
		}
	}
	return nil
}

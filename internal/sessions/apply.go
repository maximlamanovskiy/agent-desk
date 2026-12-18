package sessions

import (
	"context"
	"database/sql"

	"agent-desk/internal/contract"
)

const Schema = `
CREATE TABLE IF NOT EXISTS desk_connections(
 agent TEXT,thread TEXT,connection TEXT,generation INTEGER NOT NULL,
 cwd TEXT,terminal TEXT,terminal_session TEXT,pane TEXT,
 state TEXT,seen TEXT,turn TEXT,new_work INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(agent,thread,connection),UNIQUE(agent,thread,generation));
CREATE TABLE IF NOT EXISTS desk_windows(
 kind TEXT NOT NULL, id TEXT NOT NULL, window_id TEXT NOT NULL, PRIMARY KEY(kind,id));
CREATE TABLE IF NOT EXISTS launch_evidence(operation TEXT PRIMARY KEY,thread TEXT UNIQUE,terminal TEXT,pane TEXT);
CREATE TABLE IF NOT EXISTS desk_launches(
 id TEXT PRIMARY KEY,proof TEXT UNIQUE,mode TEXT NOT NULL,owner TEXT NOT NULL,assignment TEXT UNIQUE,
 cwd TEXT NOT NULL,name TEXT NOT NULL,detail TEXT NOT NULL,reconciled INTEGER NOT NULL DEFAULT 0,terminal_session TEXT,thread TEXT UNIQUE);
`

func Apply(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	switch c.Op {
	case "recoverClaim":
		return register(ctx, tx, c)
	case "reconcileLaunch":
		return reconcile(ctx, tx, c)
	case "observe":
		return observe(ctx, tx, c)
	case "launchStatus":
		return status(ctx, tx, c)
	case "startDispatcher", "sessions":
		return panel(ctx, tx, c)
	default:
		return nil, contract.Fail("invalid_request")
	}
}
func panel(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if c.Actor != "user" {
		return nil, contract.Fail("forbidden")
	}
	if c.Op == "sessions" {
		return sessions(ctx, tx, c)
	}
	return reserve(ctx, tx, c)
}

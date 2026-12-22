package sessions

import (
	"context"
	"database/sql"

	"agent-desk/internal/contract"
)

const Schema = `
CREATE TABLE IF NOT EXISTS worker_tabs(operation TEXT PRIMARY KEY,reference TEXT NOT NULL,window TEXT NOT NULL,surface TEXT NOT NULL,selection TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS desk_connections(
 agent TEXT,thread TEXT,connection TEXT,generation INTEGER NOT NULL,
 cwd TEXT,host_type TEXT,host_ref TEXT,surface TEXT,
 state TEXT,seen TEXT,turn TEXT,new_work INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(agent,thread,connection),UNIQUE(agent,thread,generation));
CREATE TABLE IF NOT EXISTS desk_routes(
 kind TEXT NOT NULL, id TEXT NOT NULL, host TEXT NOT NULL,target TEXT NOT NULL, PRIMARY KEY(kind,id));
CREATE TABLE IF NOT EXISTS launch_evidence(operation TEXT PRIMARY KEY,thread TEXT UNIQUE,host_ref TEXT,surface TEXT);
CREATE TABLE IF NOT EXISTS desk_launches(
 id TEXT PRIMARY KEY,proof TEXT UNIQUE,mode TEXT NOT NULL,owner TEXT NOT NULL,assignment TEXT UNIQUE,
 cwd TEXT NOT NULL,name TEXT NOT NULL,detail TEXT NOT NULL,reconciled INTEGER NOT NULL DEFAULT 0,host_ref TEXT,thread TEXT UNIQUE);
`

func (rt Runtime) Apply(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	switch c.Op {
	case "recoverClaim":
		return register(ctx, tx, c)
	case "reconcileLaunch":
		return rt.reconcile(ctx, tx, c)
	case "observe":
		return rt.observe(ctx, tx, c)
	case "launchStatus":
		return rt.status(ctx, tx, c)
	case "startDispatcher", "sessions":
		return rt.panel(ctx, tx, c)
	default:
		return nil, contract.Fail("invalid_request")
	}
}
func (rt Runtime) panel(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if c.Actor != "user" {
		return nil, contract.Fail("forbidden")
	}
	if c.Op == "sessions" {
		return rt.sessions(ctx, tx, c)
	}
	return rt.Reserve(ctx, tx, c)
}

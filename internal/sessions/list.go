package sessions

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
	"strconv"
)

func (rt Runtime) sessions(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	offset, err := pageOffset(c.Fields["cursor"])
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT c.thread,coalesce(l.name,c.thread),c.cwd,CASE WHEN unixepoch(c.seen)<unixepoch()-300 THEN 'unknown' ELSE c.state END,c.host_type,c.connection,c.seen,c.generation,c.host_ref,coalesce(d.host,'')
 FROM desk_connections c LEFT JOIN desk_launches l ON l.thread=c.thread LEFT JOIN desk_routes d ON d.kind='dispatcher' AND d.id=c.thread
 WHERE c.generation=(SELECT max(generation) FROM desk_connections WHERE agent=c.agent AND thread=c.thread)
 AND c.state!='offline' AND (?1='' OR c.thread=?1)
 ORDER BY c.thread LIMIT 51 OFFSET ?2`, c.Fields["sessionId"], offset)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := contract.Result{}
	items := []map[string]any{}
	for rows.Next() {
		var id, name, cwd, state, kind, connection, seen, ref, route string
		var generation int
		if err := rows.Scan(&id, &name, &cwd, &state, &kind, &connection, &seen, &generation, &ref, &route); err != nil {
			return nil, err
		}
		items = append(items, map[string]any{"sessionId": id, "name": name, "cwd": cwd, "state": state, "host": kind, "hostRef": ref, "launchHost": route, "focusable": rt.focusable(kind, ref), "connectionId": connection, "lastSeen": seen, "generation": generation})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) > 50 {
		items = items[:50]
		result["cursor"] = strconv.Itoa(offset + 50)
	}
	result["hosts"] = rt.Options()
	result["sessions"] = items
	result["launches"], err = rt.launches(ctx, tx, c)
	return result, err
}

func (rt Runtime) status(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if c.Fields["operationId"] == "" {
		return nil, contract.Fail("invalid_request")
	}
	items, err := rt.launches(ctx, tx, c)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, contract.Fail("not_found")
	}
	return items[0], nil
}

func (rt Runtime) launches(ctx context.Context, tx *sql.Tx, c contract.Command) ([]map[string]any, error) {
	rows, err := tx.QueryContext(ctx, `SELECT mode,id,detail,name,coalesce(thread,''),coalesce(assignment,'')
 FROM desk_launches WHERE (?1='user' OR owner=?1) AND ((?2='' AND detail NOT IN ('connected','failed')) OR id=?2) ORDER BY rowid DESC`, c.Actor, c.Fields["operationId"])
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []map[string]any{}
	for rows.Next() {
		var mode, id, detail, name, thread, assignment string
		if err := rows.Scan(&mode, &id, &detail, &name, &thread, &assignment); err != nil {
			return nil, err
		}
		state := "pending"
		if detail == "connected" {
			state = "succeeded"
		}
		if detail == "failed" || detail == "uncertain" {
			state = "failed"
		}
		items = append(items, map[string]any{"operationId": id, "host": mode, "canReconcile": rt.reconcilable(mode, detail), "detail": detail, "name": name, "sessionId": thread, "assignmentId": assignment, "status": state})
	}
	return items, rows.Err()
}

func pageOffset(cursor string) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(cursor)
	if err != nil || n < 0 {
		return 0, contract.Fail("invalid_request")
	}
	return n, nil
}
func (rt Runtime) reconcilable(mode, detail string) bool {
	return detail == "uncertain" || (rt.manual(mode) && detail == "awaiting")
}

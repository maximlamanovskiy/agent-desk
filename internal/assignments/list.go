package assignments

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"

	"agent-desk/internal/assignments/models"
	"agent-desk/internal/contract"
)

func view(a models.Assignment) map[string]any {
	return map[string]any{
		"assignmentId": a.ID, "taskId": a.TaskID, "dispatcherId": a.Dispatcher, "workerId": a.Worker,
		"resumeRequested": a.ResumeRequested,
		"successorId":     a.Successor, "createdWorker": a.CreatedWorker, "workerName": a.LegacyName,
		"title": a.Title, "task": a.Task, "criterion": a.Criterion, "constraints": a.Constraints,
		"stage": a.Stage, "reason": a.Reason, "note": a.Note, "due": a.Due, "questionId": a.QuestionID,
		"actor": a.Actor, "revision": a.Revision, "termsVersion": a.TermsVersion, "created": a.Created,
	}
}

func list(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	cursor := c.Fields["cursor"]
	offset, err := strconv.Atoi(cursor)
	if cursor != "" && (err != nil || offset < 0) {
		return nil, contract.Fail("invalid_request")
	}
	rows, err := tx.QueryContext(ctx, `
 WITH page AS (
 SELECT id,revision FROM assignment_latest
 WHERE (?1='user' OR ?1 IN (dispatcher,worker,successor))
 AND (?2='' OR ?2 IN (dispatcher,worker,successor))
 AND (?3='' OR id=?3) ORDER BY active DESC,id LIMIT 51 OFFSET ?4)
 SELECT r.id,r.snapshot FROM assignment_reports r JOIN page USING(id)
 JOIN assignment_latest l USING(id)
 ORDER BY l.active DESC,r.id,r.revision`, c.Actor, c.Fields["sessionId"], c.Fields["assignmentId"], offset)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items, err := summaries(rows)
	if err != nil {
		return nil, err
	}
	result := contract.Result{}
	if len(items) > 50 {
		result["cursor"] = strconv.Itoa(offset + 50)
		items = items[:50]
	}
	result["assignments"] = items
	if err := roles(ctx, tx, c.Actor, result); err != nil {
		return nil, err
	}
	return result, nil
}

func summaries(rows *sql.Rows) ([]map[string]any, error) {
	items := []map[string]any{}
	var history []map[string]any
	var previous string
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var a models.Assignment
		if err := json.Unmarshal([]byte(raw), &a); err != nil {
			return nil, err
		}
		if id != previous {
			previous = id
			history = nil
			items = append(items, nil)
		}
		history = append(history, view(a))
		current := view(a)
		current["history"] = history
		items[len(items)-1] = current
	}
	return items, rows.Err()
}

func roles(ctx context.Context, tx *sql.Tx, actor string, result contract.Result) error {
	rows, err := tx.QueryContext(ctx, `SELECT id,'' FROM dispatchers WHERE ?1='user' OR id=?1
 UNION ALL SELECT dispatcher,worker FROM assignment_pins WHERE ?1='user' OR ?1 IN(dispatcher,worker) ORDER BY 1,2`, actor)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	ids := []string{}
	pins := []map[string]any{}
	for rows.Next() {
		var d, w string
		if err := rows.Scan(&d, &w); err != nil {
			return err
		}
		if w == "" {
			ids = append(ids, d)
		} else {
			pins = append(pins, map[string]any{"dispatcherId": d, "workerId": w})
		}
	}
	result["dispatchers"], result["pins"] = ids, pins
	if actor == "user" {
		return pendingPins(ctx, tx, result)
	}
	return rows.Err()
}

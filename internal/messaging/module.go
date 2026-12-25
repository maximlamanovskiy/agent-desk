package messaging

import (
	"agent-desk/internal/contract"
	"context"
	"crypto/rand"
	"database/sql"
	"strconv"
)

const Schema = `
CREATE TABLE IF NOT EXISTS notices(
 sender TEXT NOT NULL DEFAULT 'user',revision INTEGER NOT NULL DEFAULT 0,id TEXT PRIMARY KEY, target TEXT NOT NULL, subject TEXT NOT NULL, object TEXT NOT NULL,
 state TEXT NOT NULL DEFAULT 'ready', attempts INTEGER NOT NULL DEFAULT 0, due INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS mailbox ON notices(target,state);
`

func Enqueue(ctx context.Context, tx *sql.Tx, subject string, result contract.Result) error {
	if extra, _ := result["alsoNotify"].(string); extra != "" {
		extraSubject, _ := result["extraSubject"].(string)
		if extraSubject == "" {
			extraSubject = subject
		}
		if err := insert(ctx, tx, extraSubject, contract.Result{"assignmentId": result["assignmentId"], "revision": result["revision"], "actor": result["actor"], "notifyThread": extra}); err != nil {
			return err
		}
	}
	return insert(ctx, tx, subject, result)
}
func insert(ctx context.Context, tx *sql.Tx, subject string, result contract.Result) error {
	target, _ := result["notifyThread"].(string)
	if target == "" {
		return nil
	}
	object, _ := result["questionId"].(string)
	if subject == "resourceDone" {
		object, _ = result["jobResult"].(string)
	}
	if id, ok := result["assignmentId"].(string); ok && id != "" {
		object = id
	}
	sender, _ := result["actor"].(string)
	if sender == "system" && result["workerId"] == target {
		sender, _ = result["dispatcherId"].(string)
	}
	if sender == "" {
		sender = "user"
	}
	revision, _ := result["revision"].(int)
	_, err := tx.ExecContext(ctx, "INSERT INTO notices(id,target,subject,object,sender,revision) VALUES(?,?,?,?,?,?)", rand.Text(), target, subject, object, sender, revision)
	return err
}

func Apply(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	switch c.Op {
	case "pending", "deliveries", "receipts":
		return list(ctx, tx, c)
	case "acknowledge":
		return change(ctx, tx, c)
	case "retry":
		if c.Actor == "user" {
			return change(ctx, tx, c)
		}
	}
	return nil, contract.Fail("forbidden")
}

func change(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	q := "UPDATE notices SET state='received' WHERE id=?1 AND target=?2"
	if c.Op == "retry" {
		q = "UPDATE notices SET state='ready',attempts=0,due=0 WHERE id=?1 AND ?2='user' AND state IN ('failed','uncertain','queued')"
	}
	r, e := tx.ExecContext(ctx, q, c.Fields["messageId"], c.Actor)
	if e != nil {
		return nil, e
	}
	n, e := r.RowsAffected()
	if n == 0 {
		return nil, contract.Fail("not_found")
	}
	return contract.Result{"ok": true}, e
}

func list(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if (c.Op == "deliveries") != (c.Actor == "user") {
		return nil, contract.Fail("forbidden")
	}
	cursor, e := strconv.ParseInt("0"+c.Fields["cursor"], 10, 64)
	if e != nil {
		return nil, contract.Fail("invalid_request")
	}
	rows, e := tx.QueryContext(ctx, `SELECT rowid,id,target,subject,object,state,sender,revision FROM notices
 WHERE (CASE ?3 WHEN 'deliveries' THEN 1 WHEN 'receipts' THEN sender=?1 ELSE target=?1 AND state!='received' END) AND rowid>?2 ORDER BY rowid LIMIT 51`, c.Actor, cursor, c.Op)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	items := []map[string]any{}
	result := contract.Result{}
	for rows.Next() {
		if len(items) == 50 {
			result["cursor"] = strconv.FormatInt(cursor, 10)
			break
		}
		var id, target, subject, obj, state, sender string
		var revision int
		if e = rows.Scan(&cursor, &id, &target, &subject, &obj, &state, &sender, &revision); e != nil {
			return nil, e
		}
		items = append(items, map[string]any{"sender": sender, "revision": revision, "messageId": id, "threadId": target, "subject": subject, "objectId": obj, "state": state})
	}
	result["messages"] = items
	return result, rows.Err()
}

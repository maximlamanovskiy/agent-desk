package questions

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
	"fmt"
)

func (op operation) pending(ctx context.Context) (contract.Result, error) {
	if op.Actor == "user" {
		return nil, contract.Fail("forbidden")
	}
	cursor, err := offset(op.Fields["cursor"])
	if err != nil {
		return nil, err
	}
	rows, err := op.query(ctx, `SELECT m.seq,m.id messageId,m.question_id questionId,m.text,m.channel,q.revision,q.status,q.text question,t.title,t.context,q.conflict
 FROM q_messages m JOIN q_questions q ON q.id=m.question_id JOIN q_topics t ON q.topic_id=t.id
 WHERE q.owner=? AND m.delivery='pending' AND m.author='user' AND m.seq>? ORDER BY m.seq LIMIT 11`, op.Actor, cursor)
	if err != nil {
		return nil, err
	}
	r := contract.Result{"answers": rows[:min(len(rows), 10)], "hasMore": len(rows) > 10}
	if len(rows) > 10 {
		r["cursor"] = fmt.Sprint(rows[9]["seq"])
	}
	return r, nil
}

func (op operation) ack(ctx context.Context) (contract.Result, error) {
	if op.Actor == "user" {
		return nil, contract.Fail("forbidden")
	}
	var owner, qid string
	id := op.Fields["messageId"]
	err := op.tx.QueryRowContext(ctx, `SELECT q.owner,q.id FROM q_messages m JOIN q_questions q ON m.question_id=q.id WHERE m.id=? AND m.author='user'`, id).Scan(&owner, &qid)
	if err == sql.ErrNoRows {
		return nil, contract.Fail("not_found")
	}
	if err != nil {
		return nil, err
	}
	if owner != op.Actor {
		return nil, contract.Fail("forbidden")
	}
	if expected := op.Fields["questionId"]; expected != "" && qid != expected {
		return nil, contract.Fail("not_found")
	}
	return contract.Result{"confirmed": true}, op.confirm(ctx, id)
}

func (op operation) confirm(ctx context.Context, id string) error {
	_, err := op.tx.ExecContext(ctx, "UPDATE q_messages SET delivery='confirmed' WHERE id=?", id)
	return err
}

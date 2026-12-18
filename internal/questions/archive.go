package questions

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
)

const eligible = `EXISTS(SELECT 1 FROM q_questions WHERE topic_id=t.id) AND NOT EXISTS(
 SELECT 1 FROM q_questions q WHERE q.topic_id=t.id AND
 (q.status<>'resolved' OR q.draft<>'' OR EXISTS(SELECT 1 FROM q_messages m WHERE m.question_id=q.id AND delivery='pending')))`

func (op operation) archive(ctx context.Context) (contract.Result, error) {
	if op.Actor != "user" {
		return nil, contract.Fail("forbidden")
	}
	if op.Op == "archiveResolved" {
		res, err := op.tx.ExecContext(ctx, `UPDATE q_topics AS t SET archived=1,revision=revision+1 WHERE archived=0 AND `+eligible)
		if err != nil {
			return nil, err
		}
		count, err := res.RowsAffected()
		return contract.Result{"changed": count}, err
	}
	return op.archiveTopic(ctx)
}

func (op operation) archiveTopic(ctx context.Context) (contract.Result, error) {
	id := op.Fields["topicId"]
	var revision int
	var ok bool
	err := op.tx.QueryRowContext(ctx, "SELECT revision,"+eligible+" FROM q_topics t WHERE t.id=?", id).Scan(&revision, &ok)
	if err == sql.ErrNoRows {
		return nil, contract.Fail("not_found")
	}
	if err != nil {
		return nil, err
	}
	if err = checkRevision(op.Fields["expectedRevision"], revision); err != nil {
		return nil, err
	}
	if op.Op == "archive" && !ok {
		return nil, contract.Fail("invalid_transition")
	}
	_, err = op.tx.ExecContext(ctx, "UPDATE q_topics SET archived=?,revision=revision+1 WHERE id=?", op.Op == "archive", id)
	return contract.Result{"topicId": id, "revision": revision + 1}, err
}

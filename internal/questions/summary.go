package questions

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
)

func ImportSummary(ctx context.Context, tx *sql.Tx, result contract.Result) error {
	tables := map[string]string{"topics": "q_topics", "questions": "q_questions", "drafts": "q_questions WHERE draft_revision!=0", "messages": "q_messages", "decisions": "q_decisions"}
	for name, table := range tables {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil {
			return err
		}
		result[name] = count
	}
	var unknown int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM q_questions WHERE owner=''").Scan(&unknown); err != nil {
		return err
	}
	result["unknownQuestionOwners"] = unknown
	return nil
}
func RestorePending(ctx context.Context, tx *sql.Tx, enqueue func(contract.Result) error) error {
	rows, e := tx.QueryContext(ctx, "SELECT DISTINCT q.id,q.owner FROM q_questions q JOIN q_messages m ON m.question_id=q.id WHERE m.delivery='pending' AND m.author='user' AND q.owner!=''")
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var id, owner string
		if e = rows.Scan(&id, &owner); e != nil {
			return e
		}
		if e = enqueue(contract.Result{"questionId": id, "notifyThread": owner}); e != nil {
			return e
		}
	}
	return rows.Err()
}

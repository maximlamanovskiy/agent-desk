package questions

import (
	"context"
	"database/sql"
)

func Blocked(ctx context.Context, tx *sql.Tx) (map[string]float64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT q.owner,max(b.asked) FROM q_blocked b JOIN q_questions q ON q.id=b.question_id
 WHERE q.status='open' AND q.waiting='user' AND q.impact='blocking' GROUP BY q.owner`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	blocked := map[string]float64{}
	for rows.Next() {
		var owner string
		var asked float64
		if err := rows.Scan(&owner, &asked); err != nil {
			return nil, err
		}
		blocked[owner] = asked
	}
	return blocked, rows.Err()
}

func (op operation) updateBlocking(ctx context.Context, id string) error {
	switch op.Op {
	case "publish", "clarify":
		_, err := op.tx.ExecContext(ctx, `INSERT INTO q_blocked(question_id)
 SELECT id FROM q_questions WHERE id=? AND impact='blocking' AND status='open' AND waiting='user'
 ON CONFLICT(question_id) DO UPDATE SET asked=excluded.asked WHERE ?='clarify'`, id, op.Op)
		return err
	case "answer", "chatAnswer", "dismissQuestion", "resolve":
		_, err := op.tx.ExecContext(ctx, "DELETE FROM q_blocked WHERE question_id=?", id)
		return err
	}
	return nil
}

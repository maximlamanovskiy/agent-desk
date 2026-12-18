package questions

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
)

func Owner(ctx context.Context, tx *sql.Tx, id string) (string, error) {
	var owner string
	err := tx.QueryRowContext(ctx, "SELECT owner FROM q_questions WHERE id=?", id).Scan(&owner)
	if err == sql.ErrNoRows {
		return "", contract.Fail("not_found")
	}
	return owner, err
}

func Count(ctx context.Context, tx *sql.Tx, id string) (int, error) {
	var n int
	e := tx.QueryRowContext(ctx, `SELECT count(*) FROM q_questions q JOIN q_topics t ON t.id=q.topic_id
 WHERE q.owner=? AND q.waiting='user' AND q.status='open' AND t.archived=0`, id).Scan(&n)
	return n, e
}

package messaging

import (
	"context"
	"database/sql"
	"errors"
)

type notifier interface {
	Notify(context.Context, string, string) string
}

func Recover(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, "UPDATE notices SET state='uncertain' WHERE state='sending'")
	return err
}

func SendNext(ctx context.Context, db *sql.DB, delivery notifier) (bool, error) {
	var id, target string
	var tries int
	err := db.QueryRowContext(ctx, `UPDATE notices SET state='sending',attempts=attempts+1 WHERE id=(
 SELECT id FROM notices WHERE state='ready' AND due<=unixepoch() ORDER BY rowid LIMIT 1)
 RETURNING id,target,attempts`).Scan(&id, &target, &tries)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	state := delivery.Notify(ctx, target, id)
	if state == "ready" && tries >= 3 {
		state = "failed"
	}
	_, err = db.ExecContext(ctx, `UPDATE notices SET state=?,due=unixepoch()+CASE attempts WHEN 1 THEN 2 ELSE 10 END
 WHERE id=? AND state='sending'`, state, id)
	return true, err
}

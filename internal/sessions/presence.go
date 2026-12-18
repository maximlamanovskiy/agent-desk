package sessions

import (
	"context"
	"database/sql"
)

func Presence(ctx context.Context, tx *sql.Tx, id string) (string, bool, error) {
	var name string
	var online bool
	err := tx.QueryRowContext(ctx, `SELECT coalesce(l.name,c.thread),c.state!='offline'
 FROM desk_connections c LEFT JOIN desk_launches l ON l.thread=c.thread
 WHERE c.agent='codex' AND c.thread=? ORDER BY c.generation DESC LIMIT 1`, id).Scan(&name, &online)
	if err == sql.ErrNoRows {
		return id, false, nil
	}
	return name, online, err
}

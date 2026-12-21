package sessions

import (
	"context"
	"database/sql"
)

func OpenGenerations(ctx context.Context, tx *sql.Tx) (map[string]int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT thread,generation FROM desk_connections c
 WHERE state!='offline' AND generation=(SELECT max(generation) FROM desk_connections WHERE thread=c.thread)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	open := map[string]int64{}
	for rows.Next() {
		var id string
		var generation int64
		if err := rows.Scan(&id, &generation); err != nil {
			return nil, err
		}
		open[id] = generation
	}
	return open, rows.Err()
}

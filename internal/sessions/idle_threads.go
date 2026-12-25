package sessions

import (
	"context"
	"database/sql"
)

func IdleThreads(ctx context.Context, tx *sql.Tx, blocked map[string]float64) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT thread,state='idle',unixepoch(seen,'subsec'),unixepoch('now','subsec')-300
 FROM desk_connections c WHERE state!='offline' AND unixepoch(seen,'subsec') IS NOT NULL
 AND generation=(SELECT max(generation) FROM desk_connections WHERE thread=c.thread)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	idle := map[string]bool{}
	for rows.Next() {
		var thread string
		var stopped bool
		var seen, cutoff float64
		if err := rows.Scan(&thread, &stopped, &seen, &cutoff); err != nil {
			return nil, err
		}
		asked, waiting := blocked[thread]
		idle[thread] = stopped && seen <= cutoff || waiting && asked >= seen && asked <= cutoff
	}
	return idle, rows.Err()
}

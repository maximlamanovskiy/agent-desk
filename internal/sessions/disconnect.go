package sessions

import (
	"context"
	"database/sql"
	"encoding/json"
)

type connectionProbe interface {
	ID() string
	Disconnected(string) bool
}

func Disconnect(ctx context.Context, db *sql.DB, agent connectionProbe) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	ended, err := endedConnections(ctx, tx, agent)
	if err != nil || len(ended) == 0 {
		return false, err
	}
	ids, err := json.Marshal(ended)
	if err != nil {
		return false, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE desk_connections SET state='offline' WHERE rowid IN (SELECT value FROM json_each(?))`, string(ids))
	if err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func endedConnections(ctx context.Context, tx *sql.Tx, agent connectionProbe) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT c.rowid,c.connection FROM desk_connections c
 WHERE agent=? AND state!='offline' AND generation=(SELECT max(generation)
 FROM desk_connections WHERE agent=c.agent AND thread=c.thread)`, agent.ID())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ended []int64
	for rows.Next() {
		var row int64
		var id string
		if err := rows.Scan(&row, &id); err != nil {
			return nil, err
		}
		if agent.Disconnected(id) {
			ended = append(ended, row)
		}
	}
	return ended, rows.Err()
}

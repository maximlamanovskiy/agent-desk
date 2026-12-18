package sessions

import (
	"context"
	"database/sql"
	"encoding/json"
)

func ConnectedIDs(ctx context.Context, tx *sql.Tx, ids []string) ([]string, error) {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT c.thread FROM desk_connections c
 WHERE c.agent='codex' AND c.thread IN (SELECT value FROM json_each(?))
 AND c.generation=(SELECT max(generation) FROM desk_connections WHERE agent=c.agent AND thread=c.thread)
 AND c.state!='offline' ORDER BY c.thread`, string(encoded))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	active := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		active = append(active, id)
	}
	return active, rows.Err()
}

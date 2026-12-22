package sessions

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
)

func ThreadNames(ctx context.Context, db *sql.DB, ids []string) (map[string]string, error) {
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT c.thread,coalesce(l.name,''),c.cwd
 FROM desk_connections c LEFT JOIN desk_launches l ON l.thread=c.thread
 WHERE c.thread IN (SELECT value FROM json_each(?))
 AND c.generation=(SELECT max(generation) FROM desk_connections WHERE agent=c.agent AND thread=c.thread)`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[string]string{}
	for rows.Next() {
		var id, name, cwd string
		if err := rows.Scan(&id, &name, &cwd); err != nil {
			return nil, err
		}
		if name == "" || name == id {
			name = projectName(cwd, id)
		}
		names[id] = name
	}
	return names, rows.Err()
}

func projectName(cwd, id string) string {
	short := id[max(0, len(id)-8):]
	project := filepath.Base(cwd)
	if project == "." || project == "/" {
		return short
	}
	return project + " · " + short
}

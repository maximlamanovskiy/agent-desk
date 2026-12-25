package resources

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
)

func (s Scope) list(ctx context.Context, tx *sql.Tx, cursor string) (contract.Result, error) {
	if cursor != "" && !validName.MatchString(cursor) {
		return nil, contract.Fail("invalid_request")
	}
	rows, err := tx.QueryContext(ctx, `SELECT r.name,r.description,r.capacity,r.revision,coalesce(c.owner,''),coalesce(c.kind,''),coalesce(c.reason,''),coalesce(unixepoch()-c.started,0),coalesce(c.id,''),coalesce(c.generation,0)
 FROM (SELECT * FROM resources WHERE name>? ORDER BY name LIMIT 51) r LEFT JOIN resource_claims c ON c.name=r.name ORDER BY r.name,c.seq`, cursor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return s.readPage(rows)
}
func (s Scope) readPage(rows *sql.Rows) (contract.Result, error) {
	items := []map[string]any{}
	var item map[string]any
	for rows.Next() {
		var name, description, owner, kind, reason, id string
		var limit int
		var seconds, revision, generation int64
		if err := rows.Scan(&name, &description, &limit, &revision, &owner, &kind, &reason, &seconds, &id, &generation); err != nil {
			return nil, err
		}
		if item["name"] != name {
			if len(items) == 50 {
				return contract.Result{"resources": items, "cursor": item["name"]}, nil
			}
			item = map[string]any{"name": name, "revision": revision, "description": description, "limit": limit, "used": 0, "claims": []map[string]any{}}
			items = append(items, item)
		}
		if kind == "" || !s.active(id, kind, s.Open[owner] == generation) {
			continue
		}
		appendClaim(item, map[string]any{"owner": owner, "kind": kind, "reason": reason, "seconds": seconds, "idle": kind == "manual" && s.Idle[owner]})
	}
	return contract.Result{"resources": items}, rows.Err()
}

func appendClaim(item, claim map[string]any) {
	if claim["kind"] != "wait" {
		item["used"] = item["used"].(int) + 1
	}
	item["claims"] = append(item["claims"].([]map[string]any), claim)
}

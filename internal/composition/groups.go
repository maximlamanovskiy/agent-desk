package composition

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/sessions"
	"context"
	"database/sql"
)

func groupOwners(ctx context.Context, tx *sql.Tx, r contract.Result, rows []map[string]any) error {
	groups := []map[string]any{}
	seen := map[string]bool{}
	for _, row := range rows {
		owner, _ := row["owner"].(string)
		if row["externalOwner"] != true || seen[owner] {
			continue
		}
		name, online, err := sessions.Presence(ctx, tx, owner)
		if err != nil {
			return err
		}
		groups = append(groups, map[string]any{"id": owner, "name": name, "offline": !online})
		seen[owner] = true
	}
	r["externalGroups"] = groups
	return nil
}

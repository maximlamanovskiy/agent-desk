package sessions

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/host"
	"context"
	"database/sql"
)

func (rt Runtime) focusable(kind, ref string) bool {
	e, err := rt.Find(kind)
	if err != nil || e.ValidateReference(ref) != nil {
		return false
	}
	_, ok := e.SessionHost.(host.Focuser)
	return ok
}
func (rt Runtime) Focus(ctx context.Context, db *sql.DB, id string) error {
	var kind, ref, state string
	err := db.QueryRowContext(ctx, `SELECT host_type,host_ref,state FROM desk_connections WHERE thread=? ORDER BY generation DESC LIMIT 1`, id).Scan(&kind, &ref, &state)
	if err != nil || state == "offline" {
		return contract.Fail("not_found")
	}
	if !rt.focusable(kind, ref) {
		return contract.Fail("host_unavailable")
	}
	e, _ := rt.Find(kind)
	return e.SessionHost.(host.Focuser).Focus(ctx, ref)
}

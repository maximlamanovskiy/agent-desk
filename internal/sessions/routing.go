package sessions

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/host"
	"context"
	"database/sql"
	"os"
	"path/filepath"
)

type Runtime struct{ host.Registry }

func (rt Runtime) Bind(ctx context.Context, tx *sql.Tx, c contract.Command) error {
	if c.Fields["host"] == "" && c.Fields["target"] == "" {
		return nil
	}
	entry, target, err := rt.route(ctx, tx, c)
	if err != nil {
		return err
	}
	return bindRoute(ctx, tx, c.Fields["sessionId"], entry.ID, target)
}

func bindRoute(ctx context.Context, tx *sql.Tx, id, kind, target string) error {
	_, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO desk_routes(kind,id,host,target) VALUES('dispatcher',?,?,?)", id, kind, target)
	return err
}
func (rt Runtime) route(ctx context.Context, tx *sql.Tx, c contract.Command) (host.Entry, string, error) {
	kind, target := c.Fields["host"], c.Fields["target"]
	if len(rt.Entries) == 0 {
		return host.Entry{}, "", contract.Fail("launch_disabled")
	}
	if c.Op == "assign" {
		err := tx.QueryRowContext(ctx, "SELECT host,target FROM desk_routes WHERE kind='dispatcher' AND id=?", c.Actor).Scan(&kind, &target)
		if err == sql.ErrNoRows && len(rt.Entries) == 1 && rt.Entries[0].Simulation {
			return rt.Entries[0], "", nil
		}
		if err != nil {
			return host.Entry{}, "", contract.Fail("target_required")
		}
	}
	return rt.validate(kind, target)
}
func (rt Runtime) validate(kind, target string) (host.Entry, string, error) {
	if kind == "" {
		kind = rt.Entries[0].ID
	}
	e, err := rt.Find(kind)
	if err != nil {
		return e, "", err
	}
	if err = e.ValidateTarget(target); err != nil {
		return e, "", contract.Fail("target_required")
	}
	return e, target, nil
}
func inheritRoute(ctx context.Context, tx *sql.Tx, id string) error {
	_, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO desk_routes(kind,id,host,target) SELECT 'dispatcher',l.thread,r.host,r.target FROM desk_launches l JOIN desk_routes r ON r.kind='launch' AND r.id=l.id WHERE l.thread=?`, id)
	return err
}
func permitted(cwd string) bool {
	if os.Getenv("AGENT_DESK_PERSONAL") != "1" && host.Inside(os.Getenv("AGENT_DESK_PROFILE"), cwd) {
		return true
	}
	root, err := filepath.EvalSymlinks(os.Getenv("AGENT_DESK_CWD_ROOT"))
	if err != nil || !filepath.IsAbs(root) || root == "/" {
		return false
	}
	return root == cwd || host.Inside(root, cwd)
}
func (rt Runtime) manual(kind string) bool {
	e, err := rt.Find(kind)
	return err == nil && !e.Direct && !e.Simulation
}
func (rt Runtime) validReference(ctx context.Context, tx *sql.Tx, id, ref string) bool {
	var kind string
	if tx.QueryRowContext(ctx, "SELECT mode FROM desk_launches WHERE id=?", id).Scan(&kind) != nil {
		return false
	}
	e, err := rt.Find(kind)
	return err == nil && rt.manual(kind) && e.ValidateReference(ref) == nil
}

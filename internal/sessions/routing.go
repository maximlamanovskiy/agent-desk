package sessions

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
	"os"
	"path/filepath"
)

func BindWindow(ctx context.Context, tx *sql.Tx, id, window string) error {
	if window == "" {
		return nil
	}
	if !terminalSession.MatchString(window) {
		return contract.Fail("window_required")
	}
	_, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO desk_windows VALUES('dispatcher',?,?)", id, window)
	return err
}
func routedLaunch(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	window := c.Fields["windowId"]
	if c.Op == "assign" {
		err := tx.QueryRowContext(ctx, "SELECT window_id FROM desk_windows WHERE kind='dispatcher' AND id=?", c.Actor).Scan(&window)
		if err != nil {
			return nil, contract.Fail("window_required")
		}
	}
	if !terminalSession.MatchString(window) {
		return nil, contract.Fail("window_required")
	}
	result, err := createLaunch(ctx, tx, c)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO desk_windows VALUES('launch',?,?)", result["operationId"], window)
	return result, err
}
func inheritWindow(ctx context.Context, tx *sql.Tx, id string) error {
	_, e := tx.ExecContext(ctx, `INSERT OR REPLACE INTO desk_windows SELECT 'dispatcher',l.thread,w.window_id FROM desk_windows w JOIN desk_launches l ON l.id=w.id WHERE w.kind='launch' AND l.thread=?`, id)
	return e
}
func validProfile(profile, home, code string) bool {
	if os.Getenv("AGENT_DESK_PERSONAL") != "1" {
		return inside(profile, home) && inside(profile, code)
	}
	return filepath.IsAbs(home) && home != "/" && code == filepath.Join(home, ".codex") && profile == filepath.Join(home, "Library/Application Support/agent-desk")
}
func permitted(cwd string) bool {
	if os.Getenv("AGENT_DESK_PERSONAL") == "1" {
		return approvedDirectory(cwd)
	}
	return inside(os.Getenv("AGENT_DESK_PROFILE"), cwd) || approvedDirectory(cwd)
}

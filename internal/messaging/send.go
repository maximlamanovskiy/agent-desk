package messaging

import (
	"context"
	"database/sql"
	"errors"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var uuid = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func Recover(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, "UPDATE notices SET state='uncertain' WHERE state='sending'")
	return err
}

func SendNext(ctx context.Context, db *sql.DB, remote string) (bool, error) {
	var id, target string
	var tries int
	err := db.QueryRowContext(ctx, `UPDATE notices SET state='sending',attempts=attempts+1 WHERE id=(
 SELECT id FROM notices WHERE state='ready' AND due<=unixepoch() ORDER BY rowid LIMIT 1)
 RETURNING id,target,attempts`).Scan(&id, &target, &tries)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	state := send(ctx, target, id, remote)
	if state == "ready" && tries >= 3 {
		state = "failed"
	}
	_, err = db.ExecContext(ctx, `UPDATE notices SET state=?,due=unixepoch()+CASE attempts WHEN 1 THEN 2 ELSE 10 END
 WHERE id=? AND state='sending'`, state, id)
	return true, err
}

func send(ctx context.Context, target, id, remote string) string {
	if !uuid.MatchString(target) {
		return "failed"
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	args := []string{"queue", "--thread", target, "--message", "AGENT_DESK_NOTICE " + id + " · Read pending via MCP and acknowledge only this message.", "--resume"}
	if remote != "" {
		args = append(args, "--remote", remote)
	}
	out, err := exec.CommandContext(ctx, "codex", args...).CombinedOutput()
	if errors.Is(err, exec.ErrNotFound) {
		return "ready"
	}
	if err != nil || strings.Contains(strings.ToLower(string(out)), "warning") {
		return "uncertain"
	}
	return "queued"
}

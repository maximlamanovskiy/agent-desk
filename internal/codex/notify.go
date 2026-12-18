package codex

import (
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var uuid = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func (Adapter) Notify(ctx context.Context, target, id string) string {
	remote, enabled := queueRemote()
	if !enabled {
		return "ready"
	}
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

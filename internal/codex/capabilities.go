package codex

import (
	"context"
	"os/exec"
	"strings"
	"time"

	"agent-desk/internal/contract"
)

func Capabilities(ctx context.Context) contract.Result {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	version := query(ctx, "codex", "--version")
	queue := query(ctx, "codex", "queue", "--help")
	return contract.Result{
		"codex": version, "testedVersion": version == "codex-cli 0.179.0",
		"queue":  strings.Contains(queue, "--thread") && strings.Contains(queue, "--message"),
		"resume": strings.Contains(queue, "--resume"), "receipt": "requires recipient MCP acknowledge",
		"hooks":                strings.Contains(query(ctx, "codex", "--help"), "hook-trust"),
		"mcp":                  strings.Contains(query(ctx, "codex", "mcp", "--help"), "list"),
		"plugins":              strings.Contains(query(ctx, "codex", "plugin", "--help"), "marketplace"),
		"automaticChatAnswers": false,
	}
}

func query(ctx context.Context, bin string, args ...string) string {
	out, err := exec.CommandContext(ctx, bin, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

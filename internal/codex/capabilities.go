package codex

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"agent-desk/internal/contract"
)

func Capabilities(ctx context.Context) contract.Result {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	version := query(ctx, "codex", "--version")
	queue := query(ctx, "codex", "queue", "--help")
	home, err := os.UserHomeDir()
	if err != nil {
		return contract.Result{"available": false}
	}
	rex := filepath.Join(home, ".config", "rex")
	config, _ := os.ReadFile(filepath.Join(rex, "init.lua"))
	_, route := os.Stat(filepath.Join(rex, "runtime", "questions.py"))
	return contract.Result{
		"codex": version, "testedVersion": version == "codex-cli 0.179.0",
		"queue":  strings.Contains(queue, "--thread") && strings.Contains(queue, "--message"),
		"resume": strings.Contains(queue, "--resume"), "receipt": "requires recipient MCP acknowledge",
		"hooks":                strings.Contains(query(ctx, "codex", "--help"), "hook-trust"),
		"mcp":                  strings.Contains(query(ctx, "codex", "mcp", "--help"), "list"),
		"plugins":              strings.Contains(query(ctx, "codex", "plugin", "--help"), "marketplace"),
		"automaticChatAnswers": false, "agterm": bundle(ctx, "agterm"), "rex": bundle(ctx, "Rex"),
		"rexRouteConfigured": route == nil && strings.Contains(string(config), "runtime/questions.py") && strings.Contains(string(config), `name = "questions"`),
	}
}

func bundle(ctx context.Context, name string) string {
	return query(ctx, "/usr/bin/plutil", "-extract", "CFBundleShortVersionString", "raw", "-o", "-", "/Applications/"+name+".app/Contents/Info.plist")
}

func query(ctx context.Context, bin string, args ...string) string {
	out, err := exec.CommandContext(ctx, bin, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

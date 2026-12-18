package platform

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

func DesktopHandler(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "xdg-mime", "query", "default", "x-scheme-handler/codex").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

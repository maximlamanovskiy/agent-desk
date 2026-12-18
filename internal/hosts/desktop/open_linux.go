package desktop

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/platform"
	"context"
	"os/exec"
	"time"
)

func openThread(ctx context.Context, address string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if platform.DesktopHandler(ctx) == "" {
		return contract.Fail("host_unavailable")
	}
	return exec.CommandContext(ctx, "xdg-open", address).Run()
}

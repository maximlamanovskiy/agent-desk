package desktop

import (
	"context"
	"os/exec"
)

func openThread(ctx context.Context, address string) error {
	return exec.CommandContext(ctx, "/usr/bin/open", address).Run()
}

package agterm

import (
	"agent-desk/internal/host"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
)

func (h Host) Close(ctx context.Context, target host.WorkerTab) error {
	if !validAddress(target) || !filepath.IsAbs(os.Getenv("AGTERM_SOCKET")) {
		return errors.New("invalid worker tab")
	}
	args := []string{"session", "close", "--target", target.Reference, "--undoable", "--window", target.Window, "--json"}
	return exec.CommandContext(ctx, "agtermctl", withSocket(args)...).Run()
}

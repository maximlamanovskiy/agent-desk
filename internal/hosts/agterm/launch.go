package agterm

import (
	"agent-desk/internal/host"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"time"
)

func (h Host) Launch(ctx context.Context, r host.Launch) (host.Receipt, error) {
	if h.ValidateTarget(r.Target) != nil {
		return host.Receipt{}, host.ErrNotStarted
	}
	cmd, err := h.Agent.Command(r)
	if err != nil {
		return host.Receipt{}, host.ErrNotStarted
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	args := []string{"session", "new", "--cwd", r.CWD, "--name", r.Name, "--no-select", "--command", cmd, "--window", r.Target, "--json"}
	cli := exec.CommandContext(ctx, "agtermctl", withSocket(args)...)
	if cli.Err != nil || !available(ctx, r.Target) {
		return host.Receipt{}, host.ErrNotStarted
	}
	raw, err := cli.Output()
	if err != nil {
		return host.Receipt{}, errors.New("agterm launch unconfirmed")
	}
	receipt, err := h.receipt(raw)
	if err == nil && !r.Dispatcher {
		receipt.Worker = initialTab(ctx, r.Target, receipt.Reference)
	}
	return receipt, err
}
func (h Host) receipt(raw []byte) (host.Receipt, error) {
	var reply struct {
		OK     bool
		Result struct{ ID string }
	}
	if json.Unmarshal(raw, &reply) != nil || !reply.OK || h.ValidateReference(reply.Result.ID) != nil {
		return host.Receipt{}, errors.New("invalid agterm receipt")
	}
	return host.Receipt{Reference: reply.Result.ID}, nil
}
func withSocket(args []string) []string {
	if path := os.Getenv("AGTERM_SOCKET"); path != "" {
		return append(args, "--socket", path)
	}
	return args
}

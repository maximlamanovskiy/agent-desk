package agterm

import (
	"agent-desk/internal/contract"
	"context"
	"encoding/json"
	"os/exec"
	"time"
)

func (h Host) Focus(ctx context.Context, ref string) error {
	if err := h.ValidateReference(ref); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	raw, e := exec.CommandContext(ctx, "agtermctl", withSocket([]string{"tree", "--json"})...).Output()
	if e != nil {
		return contract.Fail("unavailable")
	}
	var reply struct {
		Result struct {
			Tree struct {
				Workspaces []struct{ Sessions []struct{ ID string } }
			}
		}
	}
	if json.Unmarshal(raw, &reply) != nil {
		return contract.Fail("unavailable")
	}

	if contains(reply.Result.Tree.Workspaces, ref) {
		return exec.CommandContext(ctx, "agtermctl", withSocket([]string{"session", "select", "--target", ref})...).Run()
	}
	return contract.Fail("not_found")
}
func contains(workspaces []struct{ Sessions []struct{ ID string } }, id string) bool {
	for _, w := range workspaces {
		for _, s := range w.Sessions {
			if s.ID == id {
				return true
			}
		}
	}
	return false
}

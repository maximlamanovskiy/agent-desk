package sessions

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
)

func available(ctx context.Context, id string) bool {
	args := []string{"window", "list", "--json"}
	if socket := os.Getenv("AGTERM_SOCKET"); socket != "" {
		args = append(args, "--socket", socket)
	}
	data, err := exec.CommandContext(ctx, "agtermctl", args...).Output()
	return err == nil && openWindow(data, id)
}

func openWindow(data []byte, id string) bool {
	var reply struct {
		OK     bool
		Result struct {
			Windows []struct {
				ID   string
				Open bool
			}
		}
	}
	if id == "" || strings.EqualFold(id, "active") || json.Unmarshal(data, &reply) != nil || !reply.OK {
		return false
	}
	for _, window := range reply.Result.Windows {
		if window.Open && strings.EqualFold(window.ID, id) {
			return true
		}
	}
	return false
}

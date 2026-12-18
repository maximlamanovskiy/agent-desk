package codex

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"time"

	"agent-desk/internal/contract"
)

func DoctorWithHosts(ctx context.Context, call func(context.Context, contract.Command) (contract.Result, error), info contract.Result) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	result := Capabilities(ctx)
	maps.Copy(result, info)
	status, err := call(ctx, contract.Command{Op: "status", Actor: "user"})
	result["service"] = status
	result["reachable"] = err == nil
	return json.NewEncoder(os.Stdout).Encode(result)
}

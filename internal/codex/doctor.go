package codex

import (
	"context"
	"encoding/json"
	"os"
	"time"

	"agent-desk/internal/contract"
)

func Doctor(ctx context.Context, call func(context.Context, contract.Command) (contract.Result, error)) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	result := Capabilities(ctx)
	status, err := call(ctx, contract.Command{Op: "status", Actor: "user"})
	result["service"] = status
	result["reachable"] = err == nil
	return json.NewEncoder(os.Stdout).Encode(result)
}

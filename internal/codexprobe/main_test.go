package codexprobe

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"testing"

	"agent-desk/internal/codex"
	"agent-desk/internal/contract"
	"agent-desk/internal/host"
)

func TestMain(m *testing.M) {
	if len(os.Args) != 3 {
		os.Exit(m.Run())
	}
	var err error
	switch os.Args[1] {
	case "probe-mcp":
		err = codex.MCP(context.Background(), receipt, host.Location{})
	case "probe-hook":
		err = recordHook()
	default:
		os.Exit(m.Run())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func receipt(_ context.Context, cmd contract.Command) (contract.Result, error) {
	if cmd.Op != "receipts" {
		return nil, contract.Fail("invalid_request")
	}
	return contract.Result{"confirmed": true}, os.WriteFile(os.Args[2]+"/receipt", []byte(cmd.Actor), 0600)
}

type event struct {
	Name, Thread, Turn, Prompt string
	Fields                     []string
}

func recordHook() error {
	var raw map[string]any
	if err := json.NewDecoder(os.Stdin).Decode(&raw); err != nil {
		return err
	}
	field := func(key string) string { s, _ := raw[key].(string); return s }
	e := event{Name: field("hook_event_name"), Thread: field("session_id"), Turn: field("turn_id"), Fields: slices.Sorted(maps.Keys(raw))}
	switch p := field("prompt"); p {
	case "alpha", "beta", "gamma", "delta":
		e.Prompt = p
	}
	f, err := os.OpenFile(os.Args[2]+"/events", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(e)
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

package codex

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"time"

	"agent-desk/internal/contract"
	"agent-desk/internal/host"
)

type request struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  parameters      `json:"params"`
}

type parameters struct {
	Protocol string `json:"protocolVersion"`
	Meta     struct {
		Thread string `json:"threadId"`
	} `json:"_meta"`
	Name string                     `json:"name"`
	Args map[string]json.RawMessage `json:"arguments"`
}

func MCP(ctx context.Context, call func(context.Context, contract.Command) (contract.Result, error), location host.Location) error {
	return serve(ctx, boundCaller(call, connectionID(location)), os.Stdin, os.Stdout)
}

func boundCaller(call caller, id string) caller {
	return func(ctx context.Context, c contract.Command) (contract.Result, error) {
		if c.Op == "acquireResource" || c.Op == "releaseResource" {
			c.Fields["connectionId"] = id
		}
		return call(ctx, c)
	}
}

func serve(ctx context.Context, call caller, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(nil, maxInput+1)
	enc := json.NewEncoder(out)
	for scanner.Scan() {
		response := rpc(ctx, call, scanner.Bytes())
		if response == nil {
			continue
		}
		if err := enc.Encode(response); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func rpc(ctx context.Context, call caller, line []byte) map[string]any {
	var r request
	if json.Unmarshal(line, &r) != nil || r.Version != "2.0" {
		return map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": -32600, "message": "Invalid request"}}
	}
	if r.ID == nil {
		return nil
	}
	return dispatch(ctx, call, r)
}

func dispatch(ctx context.Context, call caller, r request) map[string]any {
	reply := map[string]any{"jsonrpc": "2.0", "id": r.ID}
	switch r.Method {
	case "initialize":
		reply["result"] = map[string]any{"protocolVersion": protocol(r.Params.Protocol), "capabilities": map[string]any{"tools": struct{}{}}, "serverInfo": map[string]string{"name": "agent-desk", "version": "0.2.0"}}
	case "ping":
		reply["result"] = struct{}{}
	case "tools/list":
		reply["result"] = map[string]any{"tools": catalog()}
	case "tools/call":
		reply["result"] = invoke(ctx, call, r.Params)
	default:
		reply["error"] = map[string]any{"code": -32601, "message": "Method not found"}
	}
	return reply
}

func protocol(version string) string {
	switch version {
	case "2024-11-05", "2025-03-26", "2025-06-18":
		return version
	default:
		return "2025-11-25"
	}
}

func invoke(ctx context.Context, call caller, p parameters) map[string]any {
	if !threadPattern.MatchString(p.Meta.Thread) {
		return failure("unauthenticated")
	}
	p, err := normalize(p)
	if err != nil {
		return failure("invalid_request")
	}
	for _, t := range tools {
		if t.Name != p.Name {
			continue
		}
		cmd, err := t.command(p.Meta.Thread, p.Args)
		if err != nil {
			return invalidArguments(p.Args)
		}
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		result, err := call(ctx, cmd)
		if err != nil {
			return explain(ctx, call, cmd, err)
		}
		return output(result, false)
	}
	return failure("invalid_request")
}

func failure(code string) map[string]any {
	switch code {
	case "host_unavailable", "target_required", "launch_disabled", "capacity_reached", "confirmation_required", "invalid_request", "unauthenticated", "forbidden", "not_found", "stale_revision", "duplicate_key", "invalid_transition", "unavailable":
	default:
		code = "unavailable"
	}
	return output(contract.Result{"code": code, "message": "Agent Desk could not complete the request."}, true)
}

func output(data contract.Result, failed bool) map[string]any {
	var text bytes.Buffer
	if err := json.NewEncoder(&text).Encode(data); err != nil {
		return failure("unavailable")
	}
	return map[string]any{"content": []any{map[string]string{"type": "text", "text": text.String()}}, "isError": failed}
}

func explain(ctx context.Context, call caller, c contract.Command, err error) map[string]any {
	if err.Error() == "forbidden" && (c.Op == "assign" || c.Op == "transfer") && c.Fields["workerId"] != "" {
		r, e := call(ctx, contract.Command{Op: "ownership", Actor: c.Actor, Fields: map[string]string{"workerId": c.Fields["workerId"]}})
		if e == nil && r["dispatcherId"] != "" {
			return output(contract.Result{"code": "forbidden", "dispatcherId": r["dispatcherId"]}, true)
		}
	}
	return failure(err.Error())
}

func invalidArguments(args map[string]json.RawMessage) map[string]any {
	if raw, ok := args["requestId"]; ok {
		if _, valid := field("requestId", raw); !valid {
			return output(contract.Result{"code": "invalid_request", "message": "Omit requestId to generate it automatically or supply a UUID."}, true)
		}
	}
	return failure("invalid_request")
}

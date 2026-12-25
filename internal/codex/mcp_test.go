package codex

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"agent-desk/internal/contract"
	"agent-desk/internal/host"
)

const thread = "12345678-1234-1234-1234-123456789abc"

func TestThreadBoundary(t *testing.T) {
	t.Parallel()
	for _, params := range []string{
		`{"name":"create_resource","_meta":{"threadId":"` + thread + `"},"arguments":{"name":"tests","description":"Tests","limit":3}}`,
		`{"name":"acquire_resource","_meta":{"threadId":"` + thread + `"},"arguments":{"executor_name":"tests","reason":"Check"}}`,
		`{"name":"release_resource","_meta":{"threadId":"` + thread + `"},"arguments":{"name":"tests","hold":"h","actor":"other"}}`,
		`{"name":"setResourceLimit","_meta":{"threadId":"` + thread + `"},"arguments":{"name":"tests","limit":2}}`,
		`{"name":"deleteResource","_meta":{"threadId":"` + thread + `"},"arguments":{"name":"tests"}}`,
		`{"name":"request_independent_pins","_meta":{"threadId":"` + thread + `"},"arguments":{"snapshot":"s","batchId":"b","dispatcherId":"other"}}`,
		`{"name":"request_independent_pins","_meta":{"threadId":"` + thread + `"},"arguments":{"snapshot":"s","batchId":"b","actor":"user"}}`,
		`{"name":"decidePins","_meta":{"threadId":"` + thread + `"},"arguments":{"reference":"r","decision":"pin"}}`,
		`{"name":"pending","arguments":{"threadId":"` + thread + `"}}`,
		`{"name":"pending","_meta":{"threadId":"user"}}`,
		`{"name":"acknowledge","_meta":{"threadId":"` + thread + `"},"arguments":{"messageId":"m","actor":"user"}}`,
		`{"name":"chat_answer","_meta":{"threadId":"` + thread + `"},"arguments":{"turnId":"t","expectedRevision":1,"questionId":"q","text":"forged"}}`,
	} {
		r := rpc(t.Context(), func(context.Context, contract.Command) (contract.Result, error) {
			t.Fatal("untrusted request reached service")
			return nil, nil
		}, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":`+params+`}`))
		if r["result"].(map[string]any)["isError"] != true {
			t.Fatalf("expected rejection %v", r)
		}
	}
}

func TestResourceRequestIDs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, op, field string
		fresh           bool
	}{
		{"create_resource", "createResource", "description", true},
		{"acquire_resource", "acquireResource", "reason", true},
		{"release_resource", "releaseResource", "hold", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := parameters{Name: tc.name, Args: map[string]json.RawMessage{
				"name": json.RawMessage(`"tests"`), tc.field: json.RawMessage(`"sample"`),
			}}
			p.Meta.Thread = thread
			first := resourceCommand(t, p)
			if first.Op != tc.op || first.Actor != thread || first.Fields[tc.field] != "sample" || len(first.Fields) != 2 {
				t.Fatalf("unexpected resource command %v", first)
			}
			if changed := first.Key != resourceCommand(t, p).Key; changed != tc.fresh {
				t.Fatal("unexpected automatic request ID reuse")
			}
			p.Args["requestId"] = json.RawMessage(`"` + thread + `"`)
			if got := resourceCommand(t, p).Key; got != thread {
				t.Fatalf("explicit request ID lost: %s", got)
			}
		})
	}
}

func resourceCommand(t *testing.T, p parameters) contract.Command {
	t.Helper()
	var cmd contract.Command
	call := func(_ context.Context, c contract.Command) (contract.Result, error) {
		cmd = c
		return contract.Result{}, nil
	}
	if result := invoke(t.Context(), call, p); result["isError"] != false {
		t.Fatal(result)
	}
	return cmd
}

func TestMCPRetry(t *testing.T) {
	t.Parallel()
	const line = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"acknowledge","_meta":{"threadId":"` + thread + `"},"arguments":{"messageId":"m"}}}` + "\n"
	var output strings.Builder
	var keys []string
	err := serve(t.Context(), func(_ context.Context, c contract.Command) (contract.Result, error) {
		if c.Actor != thread || c.Op != "acknowledge" || c.Fields["messageId"] != "m" {
			t.Fatalf("wrong command %v", c)
		}
		keys = append(keys, c.Key)
		return contract.Result{"confirmed": true}, nil
	}, strings.NewReader(line+line), &output)
	if err != nil || len(keys) != 2 || keys[0] != keys[1] || !threadPattern.MatchString(keys[0]) {
		t.Fatalf("retry %v %v", keys, err)
	}
	verifyOutput(t, output.String())
}

func verifyOutput(t *testing.T, output string) {
	t.Helper()
	for _, s := range strings.Split(strings.TrimSpace(output), "\n") {
		if !json.Valid([]byte(s)) || !strings.Contains(s, "confirmed") {
			t.Fatal(s)
		}
	}
}

func TestNoticeCannotSupplyAnswer(t *testing.T) {
	t.Parallel()
	cmd, err := observe([]byte(`{"session_id":"`+thread+`","turn_id":"t","hook_event_name":"UserPromptSubmit","prompt":"AGENT_DESK_NOTICE m"}`), host.Location{})
	if err != nil || cmd.Fields["prompt"] != "" || cmd.Fields["turnId"] != "t" || cmd.Actor != thread {
		t.Fatalf("notice %v %v", cmd, err)
	}
}

func TestInvalidRequestID(t *testing.T) {
	t.Parallel()
	const line = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"create_assignment","_meta":{"threadId":"` + thread + `"},"arguments":{"assignmentId":"a","taskId":"t","task":"check","criterion":"done","constraints":"local","requestId":"task-1"}}}`
	var out strings.Builder
	if err := serve(t.Context(), nil, strings.NewReader(line), &out); err != nil || !strings.Contains(out.String(), "Omit requestId") {
		t.Fatalf("%v %s", err, out.String())
	}
}

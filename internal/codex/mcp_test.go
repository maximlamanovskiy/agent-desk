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

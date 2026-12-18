package codexprobe

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

type fixture struct {
	busy    atomic.Bool
	release chan struct{}
	asked   atomic.Bool
}

func (f *fixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "read request", 400)
		return
	}
	gamma := bytes.Contains(body, []byte("gamma"))
	if !gamma && bytes.Contains(body, []byte("beta")) {
		f.busy.Store(true)
		select {
		case <-f.release:
		case <-r.Context().Done():
			return
		}
	}
	f.respond(w, gamma, body)
}
func (f *fixture) respond(w http.ResponseWriter, gamma bool, body []byte) {
	item := `{"type":"message","id":"msg_1","role":"assistant","content":[{"type":"output_text","text":"OK"}]}`
	if gamma && !bytes.Contains(body, []byte("function_call_output")) && !f.asked.Swap(true) {
		item = `{"type":"function_call","id":"fc_a","call_id":"call_a","namespace":"mcp__probe","name":"receipts","arguments":"{}"}`
	}
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprintf(w, `data: {"type":"response.created","response":{"id":"resp_1"}}

data: {"type":"response.output_item.done","item":%s}

data: {"type":"response.completed","response":{"id":"resp_1","status":"completed","output":[]}}

`, item)
}

const config = `model_provider="fixture"
model="gpt-5"
approval_policy="never"
sandbox_mode="read-only"
check_for_update_on_startup=false
[analytics]
enabled=false
[mcp_servers.probe]
enabled=true
required=true
default_tools_approval_mode="approve"
command=%q
args=["probe-mcp",%q]
[model_providers.fixture]
name="Fixture"
base_url="%s/v1"
wire_api="responses"
[projects.%q]
trust_level="trusted"
`

func setup(t *testing.T) *probe {
	base, err := os.MkdirTemp("/tmp", "desk-")
	check(t, err)
	t.Cleanup(func() { check(t, os.RemoveAll(base)) })
	base, err = filepath.EvalSymlinks(base)
	check(t, err)
	model := &fixture{release: make(chan struct{})}
	server := httptest.NewServer(model)
	t.Cleanup(server.Close)
	t.Cleanup(func() {
		select {
		case <-model.release:
		default:
			close(model.release)
		}
	})
	original, err := os.Executable()
	check(t, err)
	binary, err := os.ReadFile(original)
	check(t, err)
	exe := filepath.Join(base, "probe")
	check(t, os.WriteFile(exe, binary, 0700))
	check(t, os.WriteFile(filepath.Join(base, "config.toml"), []byte(fmt.Sprintf(config, exe, base, server.URL, base)), 0600))
	hooks := map[string]any{}
	cmd := exe + " probe-hook " + base
	for _, name := range []string{"SessionStart", "UserPromptSubmit", "Stop", "SessionEnd"} {
		hooks[name] = []any{map[string]any{"hooks": []any{map[string]string{"type": "command", "command": cmd}}}}
	}
	data, err := json.Marshal(map[string]any{"hooks": hooks})
	check(t, err)
	check(t, os.WriteFile(filepath.Join(base, "hooks.json"), data, 0600))
	return &probe{t: t, base: base, model: model, socket: "unix://" + filepath.Join(base, "sock")}
}

package desktop

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"agent-desk/internal/host"
)

func TestDesktopLaunch(t *testing.T) {
	if os.Getenv("AGENT_DESK_TEST_DESKTOP") != "1" {
		t.Skip("requires installed Codex CLI and local sockets")
	}
	base, err := os.MkdirTemp("", "desktop-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	t.Setenv("HOME", base)
	t.Setenv("CODEX_HOME", base)
	t.Setenv("AGENT_DESK_DESKTOP_SOCKET", base+"/sock")
	t.Chdir(base)
	ready := make(chan struct{})
	server := responses(ready)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	startDaemon(ctx, t, base, server.URL)
	var bound string
	receipt, err := (Host{}).Launch(ctx, host.Launch{CWD: base, Prompt: "desk-prompt-421", OnThread: func(_ context.Context, id string) error { bound = id; return nil }})
	close(ready)
	if err != nil {
		t.Fatal(err)
	}
	if bound == "" || receipt.ThreadID != bound || receipt.Reference != bound {
		t.Fatal("missing or inconsistent thread binding")
	}
	waitUntil(ctx, t, "persisted assistant reply", func() bool {
		files, _ := filepath.Glob(base + "/sessions/*/*/*/*" + bound + ".jsonl")
		if len(files) != 1 {
			return false
		}
		raw, _ := os.ReadFile(files[0])
		return bytes.Contains(raw, []byte("desk-reply-421"))
	})
	checkNames(ctx, t, bound)
}

func checkNames(ctx context.Context, t *testing.T, bound string) {
	t.Helper()
	h := Host{}
	if err := h.RenameThread(ctx, bound, "Проверка"); err != nil {
		t.Fatal(err)
	}
	names, err := h.ThreadNames(ctx, []string{bound})
	if err != nil || names[bound] != "Проверка" {
		t.Fatalf("thread/list after rename: %v %v", names, err)
	}
	c, err := connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	if err := c.call(2, "thread/name/set", params{"threadId": bound, "name": "External"}, new(params)); err != nil {
		t.Fatal(err)
	}
	names, err = h.ThreadNames(ctx, []string{bound})
	if err != nil || names[bound] != "External" {
		t.Fatalf("external rename: %v %v", names, err)
	}
}

func startDaemon(ctx context.Context, t *testing.T, base, url string) {
	config := fmt.Sprintf(`model_provider="fixture"
model="gpt-5"
sandbox_mode="read-only"
[model_providers.fixture]
name="Fixture"
base_url="%s/v1"
wire_api="responses"
[projects."%s"]
trust_level="trusted"
`, url, base)
	if err := os.WriteFile(base+"/config.toml", []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, "codex", "app-server", "--listen", "unix://"+base+"/sock")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + base, "CODEX_HOME=" + base, "TMPDIR=" + base, "USER=" + os.Getenv("USER")}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	waitUntil(ctx, t, "temporary socket", func() bool { _, err := os.Stat(base + "/sock"); return err == nil })
}

func waitUntil(ctx context.Context, t *testing.T, name string, ready func() bool) {
	t.Helper()
	for !ready() {
		select {
		case <-ctx.Done():
			t.Fatalf("timeout waiting for %s", name)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func responses(ready <-chan struct{}) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if !bytes.Contains(raw, []byte("desk-prompt-421")) {
			http.Error(w, "missing prompt", 400)
			return
		}
		select {
		case <-ready:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"type":"response.created","response":{"id":"resp_1"}}

data: {"type":"response.output_item.done","item":{"type":"message","id":"msg_1","role":"assistant","content":[{"type":"output_text","text":"desk-reply-421"}]}}

data: {"type":"response.completed","response":{"id":"resp_1","status":"completed","output":[]}}

`)
	}))
}

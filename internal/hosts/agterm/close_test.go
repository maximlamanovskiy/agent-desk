package agterm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-desk/internal/host"
)

const sampleTree = `{"ok":true,"result":{"tree":{"workspaces":[{"sessions":[{"id":"11111111-1111-4111-8111-111111111111","active":false,"flagged":false,"split":false,"scratch":false,"overlay":false,"backedByZmx":false,"realized":true,"lastSelectedAt":10,"foreground":["/bin/codex","--no-daemon","ready"],"surfaces":[{"kind":"left","visible":true,"paneID":"22222222-2222-4222-8222-222222222222"}]}]}]}}}`

func sampleTarget() host.WorkerTab {
	return host.WorkerTab{Reference: "11111111-1111-4111-8111-111111111111", Surface: "22222222-2222-4222-8222-222222222222", Window: "33333333-3333-4333-8333-333333333333", Selection: "10"}
}

func TestUnsafeTree(t *testing.T) {
	t.Parallel()
	for name, change := range map[string][2]string{
		"selected":          {`"active":false`, `"active":true`},
		"manual visit":      {`"lastSelectedAt":10`, `"lastSelectedAt":12`},
		"unknown selection": {`"lastSelectedAt":10,`, ""},
		"hidden split":      {`"split":false`, `"hasSplit":true`},
		"extra pane":        {`"surfaces":[`, `"surfaces":[{},`},
		"wrong pane":        {"22222222", "55555555"},
		"companion":         {`"sessions":[`, `"sessions":[{"parent":"11111111-1111-4111-8111-111111111111"},`},
		"working":           {`"id":`, `"status":"active","id":`},
		"remote":            {`"visible":`, `"remote":{},"visible":`},
		"shell":             {"codex", "zsh"},
		"unknown":           {`"overlay":false,`, ""},
		"pending messages":  {`"visible":`, `"pendingMessages":1,"visible":`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			raw := strings.Replace(sampleTree, change[0], change[1], 1)
			if s, ok := findTab([]byte(raw), sampleTarget()); ok && s.safe(sampleTarget(), []string{"--no-daemon", "ready"}) {
				t.Fatal("unsafe close")
			}
		})
	}
}

type probeAgent struct{ host.AgentAdapter }

func (probeAgent) Alive(string) bool           { return true }
func (probeAgent) Prompt(bool) string          { return "ready" }
func (probeAgent) Arguments(s string) []string { return []string{"--no-daemon", s} }

func TestCloseWithExactTarget(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("AGTERM_SOCKET", filepath.Join(dir, "socket"))
	t.Setenv("TRACE", filepath.Join(dir, "args"))
	script := `#!/bin/sh
if [ "$1" = tree ]; then
 printf '%s' '` + sampleTree + `'
else
 printf '%s\n' "$@" >> "$TRACE"
fi
`
	if err := os.WriteFile(filepath.Join(dir, "agtermctl"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	h := Host{Agent: probeAgent{}}
	target := sampleTarget()
	if initial := initialTab(t.Context(), target.Window, target.Reference); initial == nil || *initial != target {
		t.Fatal("missing launch baseline")
	}
	if !h.CanClose(t.Context(), target) {
		t.Fatal("valid tab rejected")
	}
	if err := h.Close(t.Context(), target); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(os.Getenv("TRACE"))
	want := "session\nclose\n--target\n" + target.Reference + "\n--undoable\n--window\n" + target.Window + "\n--json\n--socket\n" + os.Getenv("AGTERM_SOCKET") + "\n"
	if err != nil || string(raw) != want {
		t.Fatal("unexpected close arguments")
	}
}

func TestAmbiguousTarget(t *testing.T) {
	t.Parallel()
	target := sampleTarget()
	for _, id := range []string{"active", target.Reference[:8], ""} {
		short := target
		short.Reference = id
		if validAddress(short) {
			t.Fatal("ambiguous address")
		}
	}
}

func TestNeverSelectedWorker(t *testing.T) {
	t.Parallel()
	raw := strings.Replace(sampleTree, `"lastSelectedAt":10,`, "", 1)
	raw = strings.Replace(raw, `"workspaces":`, `"app":{"version":"0.48.0"},"workspaces":`, 1)
	target := sampleTarget()
	target.Selection = ""
	s, ok := findTab([]byte(raw), target)
	if !ok || !s.safe(target, []string{"--no-daemon", "ready"}) {
		t.Fatal("unselected worker rejected")
	}
	s.LastSelectedAt = "15"
	if s.safe(target, []string{"--no-daemon", "ready"}) {
		t.Fatal("selected worker accepted")
	}
}

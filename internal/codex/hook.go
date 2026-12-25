package codex

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"agent-desk/internal/contract"
	"agent-desk/internal/host"
)

const maxInput = 256 << 10

var threadPattern = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")

type caller func(context.Context, contract.Command) (contract.Result, error)

type hookEvent struct {
	Event  string `json:"hook_event_name"`
	Thread string `json:"session_id"`
	Turn   string `json:"turn_id"`
	Prompt string `json:"prompt"`
	CWD    string `json:"cwd"`
}

const guidance = "Use $agent-desk:agent-questions for ordinary non-sensitive user decisions. Keep secrets and permission prompts out of Agent Desk. For Agent Desk dispatcher or worker tasks, use $agent-desk:dispatcher. Check pending at startup and on AGENT_DESK_NOTICE. Only delegate with authorization. Omit requestId for automatic generation. Call list_resources at startup. Follow $agent-desk:resources for shared resources and resourceDone notices. Run local tests with agent-desk run --resource tests -- COMMAND across all projects. Reuse an equivalent existing resource name if present."

func HookWithLocation(ctx context.Context, call func(context.Context, contract.Command) (contract.Result, error), location host.Location) error {
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, maxInput+1))
	if err != nil {
		return err
	}
	cmd, err := observe(raw, location)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if _, err = call(ctx, cmd); err != nil {
		return err
	}
	if cmd.Fields["event"] == "SessionStart" {
		return json.NewEncoder(os.Stdout).Encode(map[string]any{"hookSpecificOutput": map[string]string{"hookEventName": "SessionStart", "additionalContext": guidance}})
	}
	return nil
}

func observe(raw []byte, location host.Location) (contract.Command, error) {
	var e hookEvent
	if len(raw) > maxInput || json.Unmarshal(raw, &e) != nil || !threadPattern.MatchString(e.Thread) {
		return contract.Command{}, contract.Fail("invalid_request")
	}
	fields := connection(location)
	fields["cwd"] = e.CWD
	fields["event"] = e.Event
	fields["turnId"] = e.Turn
	switch e.Event {
	case "SessionStart", "SessionEnd", "Stop":
	case "UserPromptSubmit":
		classifyPrompt(e, fields)
	default:
		return contract.Command{}, contract.Fail("invalid_request")
	}
	return contract.Command{Actor: e.Thread, Op: "observe", Fields: fields, Key: key(e.Thread, "observe", fields)}, nil
}

func classifyPrompt(e hookEvent, fields map[string]string) {
	if e.Prompt == (Adapter{}).Prompt(false) {
		fields["bootstrap"] = "worker"
	} else if id := noticeID(e.Prompt); id != "" {
		fields["notice"] = id
	} else if validPrompt(e.Prompt) {
		fields["prompt"] = e.Prompt
	}
}

func noticeID(prompt string) string {
	parts := strings.SplitN(prompt, " ", 3)
	if len(parts) == 3 && len(parts[1]) == 26 && (prompt == noticePrompt(parts[1]) || prompt == priorNotice(parts[1])) {
		return parts[1]
	}
	return ""
}

func priorNotice(id string) string {
	return "AGENT_DESK_NOTICE " + id + " · Read pending via MCP. Follow $agent-desk:dispatcher for assignments or $agent-desk:agent-questions for answers. " +
		"Check current state and take the next authorized step now, even on redelivery. Skip completed steps. Acknowledge only this ID after processing. Continue without a receipt reply."
}

func connectionID(location host.Location) string {
	return os.Getenv("AGENT_DESK_OPERATION_ID") + ":" + location.Surface + ":" + strconv.Itoa(os.Getppid())
}

func connection(location host.Location) map[string]string {
	return map[string]string{
		"agent":        Adapter{}.ID(),
		"connectionId": connectionID(location),
		"launchId":     proof(),
		"host":         location.Host,
		"hostRef":      location.Reference,
		"surface":      location.Surface,
	}
}

func key(actor, op string, fields map[string]string) string {
	data, _ := json.Marshal([]any{actor, op, fields})
	sum := sha256.Sum256(data)
	sum[6] = sum[6]&15 | 128
	sum[8] = sum[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

func validPrompt(prompt string) bool {
	return len(prompt) <= 64<<10 && !strings.HasPrefix(strings.TrimSpace(prompt), "AGENT_DESK_NOTICE")
}

func proof() string {
	if os.Getenv("AGENT_DESK_LAUNCH") == "dry" {
		return os.Getenv("AGENT_DESK_LAUNCH_ID")
	}
	id := os.Getenv("AGENT_DESK_OPERATION_ID")
	profile := os.Getenv("AGENT_DESK_PROFILE")
	if !threadPattern.MatchString(id) || !filepath.IsAbs(profile) {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(profile, "launch-"+id))
	if err != nil {
		return ""
	}
	return string(b)
}

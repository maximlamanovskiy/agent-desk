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

func Hook(ctx context.Context, call func(context.Context, contract.Command) (contract.Result, error)) error {
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, maxInput+1))
	if err != nil {
		return err
	}
	cmd, err := observe(raw)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	_, err = call(ctx, cmd)
	return err
}

func observe(raw []byte) (contract.Command, error) {
	var e hookEvent
	if len(raw) > maxInput || json.Unmarshal(raw, &e) != nil || !threadPattern.MatchString(e.Thread) {
		return contract.Command{}, contract.Fail("invalid_request")
	}
	fields := connection()
	fields["cwd"] = e.CWD
	fields["event"] = e.Event
	fields["turnId"] = e.Turn
	switch e.Event {
	case "SessionStart", "SessionEnd", "Stop":
	case "UserPromptSubmit":
		if validPrompt(e.Prompt) {
			fields["prompt"] = e.Prompt
		}
	default:
		return contract.Command{}, contract.Fail("invalid_request")
	}
	return contract.Command{Actor: e.Thread, Op: "observe", Fields: fields, Key: key(e.Thread, "observe", fields)}, nil
}

func connection() map[string]string {
	launch := proof()
	pane, session := os.Getenv("AGTERM_PANE_ID"), os.Getenv("AGTERM_SESSION_ID")
	terminal := "agterm"
	if pane == "" {
		terminal = "rex"
		pane, session = os.Getenv("REX_BLOCK_ID"), os.Getenv("REX_SESSION_ID")
	}
	if pane == "" {
		terminal = ""
	}
	return map[string]string{"agent": "codex", "connectionId": os.Getenv("AGENT_DESK_OPERATION_ID") + ":" + pane + ":" + strconv.Itoa(os.Getppid()), "launchId": launch, "terminal": terminal, "terminalSession": session, "paneId": pane}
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

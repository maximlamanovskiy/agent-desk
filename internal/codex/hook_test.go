package codex

import (
	"strings"
	"testing"

	"agent-desk/internal/host"
)

func TestObserveUsesHostLocation(t *testing.T) {
	t.Parallel()
	location := host.Location{Host: "terminal", Reference: "session", Surface: "pane"}
	cmd, err := observe([]byte(`{"session_id":"`+thread+`","hook_event_name":"SessionStart","host":"other","surface":"other"}`), location)
	if err != nil {
		t.Fatal(err)
	}
	fields := cmd.Fields
	if fields["host"] != "terminal" || fields["hostRef"] != "session" || fields["surface"] != "pane" || !strings.Contains(fields["connectionId"], ":pane:") {
		t.Fatal("hook did not use the supplied host location")
	}
}

func TestNoticeRequiresExactEnvelope(t *testing.T) {
	t.Parallel()
	const id = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	msg := noticePrompt(id)
	if noticeID(msg) != id || noticeID(priorNotice(id)) != id {
		t.Fatal("missing service notice")
	}
	for _, input := range []string{"AGENT_DESK_NOTICE " + id, msg + " extra", " " + msg} {
		if noticeID(input) != "" {
			t.Fatal("ordinary input classified as a notice")
		}
	}
}

func TestHookDoesNotCopyNoticeOrLongInput(t *testing.T) {
	t.Parallel()
	for _, prompt := range []string{noticePrompt("ABCDEFGHIJKLMNOPQRSTUVWXYZ"), "AGENT_DESK_NOTICE malformed", strings.Repeat("x", 65537)} {
		fields := map[string]string{}
		classifyPrompt(hookEvent{Prompt: prompt}, fields)
		if _, ok := fields["prompt"]; ok {
			t.Fatal("hook copied excluded input")
		}
	}
}

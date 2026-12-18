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

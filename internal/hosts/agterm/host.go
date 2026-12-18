package agterm

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/host"
	"os"
	"regexp"
)

type Host struct{ Agent host.AgentAdapter }

var identifier = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func (Host) ValidateTarget(target string) error {
	if !identifier.MatchString(target) {
		return contract.Fail("target_required")
	}
	return nil
}
func Location() host.Location {
	if os.Getenv("AGTERM_PANE_ID") == "" {
		return host.Location{}
	}
	return host.Location{Host: "agterm", Reference: os.Getenv("AGTERM_SESSION_ID"), Surface: os.Getenv("AGTERM_PANE_ID")}
}

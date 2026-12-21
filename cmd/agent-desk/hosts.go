package main

import (
	"agent-desk/internal/codex"

	"agent-desk/internal/host"
	"agent-desk/internal/hosts/agterm"
	"agent-desk/internal/hosts/desktop"
	"agent-desk/internal/hosts/dry"
	"agent-desk/internal/sessions"
	"os"

	"strings"
)

func runtimeHosts() sessions.Runtime {
	agent := codex.Adapter{}
	r := sessions.Runtime{Registry: host.Registry{Agent: agent}}
	value := os.Getenv("AGENT_DESK_LAUNCH")
	if value == "dry" {
		r.Entries = []host.Entry{{ID: "dry", Label: "Simulation", Simulation: true, SessionHost: dry.Host{}}}
		return r
	}
	for _, kind := range strings.Split(value, ",") {
		switch strings.TrimSpace(kind) {
		case "agterm":
			r.Entries = append(r.Entries, host.Entry{ID: "agterm", Label: "agterm", NeedsTarget: true, SessionHost: agterm.Host{Agent: agent}})
		case "desktop":
			r.Entries = append(r.Entries, host.Entry{ID: "desktop", Label: "Codex Desktop", Direct: true, SessionHost: desktop.Host{}})
		}
	}
	return r
}
func location() host.Location {
	if loc := agterm.Location(); loc.Host != "" {
		return loc
	}
	if block := os.Getenv("REX_BLOCK_ID"); block != "" {
		return host.Location{Host: "rex", Reference: os.Getenv("REX_SESSION_ID"), Surface: block}
	}
	if desktopLocation() {
		return host.Location{Host: "desktop"}
	}
	return host.Location{}
}

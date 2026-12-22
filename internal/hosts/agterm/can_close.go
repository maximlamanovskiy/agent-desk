package agterm

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"agent-desk/internal/host"
)

type tab struct {
	ID, Parent, Status                                              string
	Active, Flagged, Split, Scratch, Overlay, BackedByZmx, Realized *bool
	HasSplit                                                        bool
	Ask, RestoreCommand                                             json.RawMessage
	LastSelectedAt                                                  json.Number
	Foreground                                                      []string
	Surfaces                                                        []struct {
		Kind, PaneID            string
		Visible                 bool
		Remote, Lead, Reconnect json.RawMessage
		PendingMessages         int
	}
}

func (h Host) CanClose(ctx context.Context, target host.WorkerTab) bool {
	if !validAddress(target) || !filepath.IsAbs(os.Getenv("AGTERM_SOCKET")) {
		return false
	}
	probe, ok := h.Agent.(interface {
		Alive(string) bool
		Arguments(string) []string
	})
	if !ok || !probe.Alive(target.Connection) {
		return false
	}
	args := probe.Arguments(h.Agent.Prompt(false))
	for range 2 {
		s, ok := readTab(ctx, target)
		if !ok || !s.safe(target, args) {
			return false
		}
	}
	return true
}

func validAddress(t host.WorkerTab) bool {
	return identifier.MatchString(t.Window) && identifier.MatchString(t.Reference) && identifier.MatchString(t.Surface)
}

func initialTab(ctx context.Context, window, ref string) *host.WorkerTab {
	target := host.WorkerTab{Window: window, Reference: ref}
	s, ok := readTab(ctx, target)
	if !ok || s.Active == nil || *s.Active || len(s.Surfaces) != 1 {
		return nil
	}
	target.Surface = s.Surfaces[0].PaneID
	target.Selection = s.LastSelectedAt.String()
	if !validAddress(target) {
		return nil
	}
	return &target
}

func readTab(ctx context.Context, target host.WorkerTab) (tab, bool) {
	raw, err := exec.CommandContext(ctx, "agtermctl", withSocket([]string{"tree", "--window", target.Window, "--json"})...).Output()
	if err != nil {
		return tab{}, false
	}
	return findTab(raw, target)
}

func findTab(raw []byte, target host.WorkerTab) (tab, bool) {
	var reply struct {
		OK     bool
		Result struct {
			Tree struct {
				App        struct{ Version string }
				Workspaces []struct{ Sessions []tab }
			}
		}
	}
	if json.Unmarshal(raw, &reply) != nil || !reply.OK {
		return tab{}, false
	}
	matches := 0
	var found tab
	for _, w := range reply.Result.Tree.Workspaces {
		for _, s := range w.Sessions {
			if strings.EqualFold(s.Parent, target.Reference) {
				return tab{}, false
			}
			if strings.EqualFold(s.ID, target.Reference) {
				found = s
				matches++
			}
		}
	}
	return found, matches == 1 && selectionKnown(found, reply.Result.Tree.App.Version)
}

func selectionKnown(t tab, version string) bool {
	if t.LastSelectedAt == "" {
		return version == "0.48.0"
	}
	value, err := t.LastSelectedAt.Float64()
	return err == nil && value >= 0
}

func (s tab) safe(target host.WorkerTab, args []string) bool {
	if !s.background() || s.Parent != "" || s.HasSplit || len(s.Surfaces) != 1 {
		return false
	}
	p := s.Surfaces[0]
	return p.Visible && p.Kind == "left" && p.PaneID == target.Surface && s.originalCommand(args, target.Selection)
}

func (s tab) background() bool {
	for _, flag := range []*bool{s.Active, s.Flagged, s.Split, s.Scratch, s.Overlay, s.BackedByZmx} {
		if flag == nil || *flag {
			return false
		}
	}
	return s.Realized != nil && *s.Realized && s.quiet()
}

func (s tab) quiet() bool {
	return (s.Status == "" || s.Status == "completed") && s.Ask == nil && s.RestoreCommand == nil
}

func (s tab) originalCommand(args []string, selection string) bool {
	if s.LastSelectedAt.String() != selection {
		return false
	}
	return len(s.Foreground) > 0 && filepath.Base(s.Foreground[0]) == "codex" && slices.Equal(s.Foreground[1:], args) && s.localPane()
}

func (s tab) localPane() bool {
	p := s.Surfaces[0]
	return p.Remote == nil && p.Lead == nil && p.Reconnect == nil && p.PendingMessages == 0
}

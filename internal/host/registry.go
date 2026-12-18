package host

import (
	"agent-desk/internal/contract"
)

type Registry struct {
	Agent   AgentAdapter
	Entries []Entry
}

func (r Registry) Find(id string) (Entry, error) {
	for _, entry := range r.Entries {
		if entry.ID == id {
			return entry, nil
		}
	}
	return Entry{}, contract.Fail("host_unavailable")
}
func (r Registry) Options() []map[string]any {
	result := []map[string]any{}
	for _, e := range r.Entries {
		result = append(result, map[string]any{"id": e.ID, "label": e.Label, "needsTarget": e.NeedsTarget})
	}
	return result
}

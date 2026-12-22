package composition

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/sessions"
	"context"
	"testing"
)

func TestRenameGuards(t *testing.T) {
	t.Parallel()
	const id = "01900000-0000-7000-8000-0123456789ab"
	for _, tc := range []struct {
		scenario, actor, name, want string
		readOnly                    bool
	}{
		{"agent", id, "New", "forbidden", false},
		{"read only", "user", "New", "forbidden", true},
		{"unknown thread", "user", "New", "forbidden", false},
		{"empty", "user", "  ", "invalid_name", false},
		{"multiple lines", "user", "A\nB", "invalid_name", false},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			d := databaseFor(t)
			d.ReadOnly = tc.readOnly
			d.RenameThread = func(context.Context, string, string) error { t.Fatal("unexpected Codex call"); return nil }
			expectError(t, d, contract.Command{Op: "renameSession", Actor: tc.actor, Key: "rename", Fields: map[string]string{"sessionId": id, "name": tc.name}}, tc.want)
		})
	}
}

func TestRenameConnectedThread(t *testing.T) {
	t.Parallel()
	const id = "01900000-0000-7000-8000-0123456789ab"
	d := databaseFor(t)
	_, err := d.Call(t.Context(), contract.Command{Op: "observe", Actor: id, Key: "start", Fields: map[string]string{"event": "SessionStart", "agent": "codex", "connectionId": "c", "cwd": "/work/project"}})
	if err != nil {
		t.Fatal(err)
	}
	names, err := sessions.ThreadNames(t.Context(), d.DB, []string{id})
	if err != nil || names[id] != "project · 456789ab" {
		t.Fatal(names, err)
	}
	var updated string
	d.RenameThread = func(_ context.Context, thread, name string) error {
		if thread != id {
			t.Fatal("wrong thread")
		}
		updated = name
		return nil
	}
	_, err = d.Call(t.Context(), contract.Command{Op: "renameSession", Actor: "user", Key: "rename", Fields: map[string]string{"sessionId": id, "name": " Review "}})
	if err != nil || updated != "Review" {
		t.Fatal(updated, err)
	}
}

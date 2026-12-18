package desktop

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopProtocol(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("OUT", filepath.Join(dir, "opened"))
	for name, script := range map[string]string{"xdg-mime": "echo chatgpt.desktop", "xdg-open": `printf '%s' "$1" > "$OUT"`} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	assertOpensID(t, t.Context())
}
func assertOpensID(t *testing.T, ctx context.Context) {
	t.Helper()
	id := "11111111-1111-4111-8111-111111111111"
	if err := (Host{}).Focus(ctx, id); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(os.Getenv("OUT"))
	if err != nil || string(got) != "codex://threads/"+id {
		t.Fatal("wrong desktop link")
	}
}

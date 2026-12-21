package codex

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"agent-desk/internal/host"
)

func TestCommandResolvesHookWithServicePath(t *testing.T) {
	profile := t.TempDir()
	bin := filepath.Join(profile, "service bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"codex": "exec agent-desk hook", "agent-desk": "test \"$1\" = hook"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("AGENT_DESK_PERSONAL", "0")
	t.Setenv("AGENT_DESK_PROFILE", profile)
	t.Setenv("HOME", bin)
	t.Setenv("CODEX_HOME", bin)
	t.Setenv("PATH", bin)

	command, err := (Adapter{}).Command(host.Launch{})
	if err != nil {
		t.Fatal(err)
	}
	terminal := exec.CommandContext(t.Context(), "/bin/sh", "-c", command)
	terminal.Env = []string{"PATH=/usr/bin:/bin"}
	if output, err := terminal.CombinedOutput(); err != nil {
		t.Fatalf("run hook: %v: %s", err, output)
	}
}

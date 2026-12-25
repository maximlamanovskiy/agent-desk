package codex

import (
	"os/exec"
	"strconv"
	"syscall"
	"testing"
	"time"
)

func TestDisconnectedBeforeWait(t *testing.T) {
	t.Parallel()
	child := exec.CommandContext(t.Context(), "/bin/sh", "-c", "exit 0")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer child.Wait()
	pid := child.Process.Pid
	conn := "::" + strconv.Itoa(pid)
	adapter := Adapter{}
	seen := time.Now()
	deadline := seen.Add(3 * time.Second)
	for !adapter.Disconnected(conn, seen) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := syscall.Kill(pid, 0); err != nil {
		t.Fatalf("expected an unreaped process: %v", err)
	}
	if !adapter.Disconnected(conn, seen) || adapter.Alive(conn) {
		t.Fatal("unreaped owner still considered alive")
	}
}

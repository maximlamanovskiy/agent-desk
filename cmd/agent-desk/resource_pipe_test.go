package main

import (
	"agent-desk/internal/contract"
	"context"
	"errors"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestResourcePipeRejectsInvalidEndpoint(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "requests"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	runner := resourceRun{job: "test", name: "tests", timeout: time.Second, call: resourcePipe(dir).call}
	grant, err := runner.admit(t.Context())
	if grant || err == nil || err.Error() != "invalid_pipe" {
		t.Fatalf("invalid endpoint: %v, %v", grant, err)
	}
}

func TestResourcePipeScope(t *testing.T) {
	t.Parallel()
	for _, c := range []contract.Command{
		{Actor: requestID(), Op: "setResourceLimit"},
		{Actor: "user", Op: "resourceRun"},
		{Actor: requestID(), Op: "releaseResource"},
	} {
		if _, err := (handler{}).runnerRequest(t.Context(), c); err == nil || err.Error() != "forbidden" {
			t.Fatalf("%s: %v", c.Op, err)
		}
	}
}

func TestResourcePipeLostReader(t *testing.T) {
	t.Parallel()
	fds := make([]int, 2)
	if err := unix.Pipe(fds); err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fds[1])
	if err := unix.Close(fds[0]); err != nil {
		t.Fatal(err)
	}
	if err := writePacket(fds[1], resourcePacket{}); err == nil || err.Error() != "unavailable" {
		t.Fatalf("lost reader: %v", err)
	}
}

func TestFullResourcePipe(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	fd, err := listenResources(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	for {
		err = writePacket(fd, resourcePacket{})
		if err != nil {
			break
		}
	}
	if !errors.Is(err, unix.EAGAIN) {
		t.Fatal(err)
	}
	p := resourcePipe(dir)
	cause := contract.Fail("unavailable")
	ctx, cancel := context.WithTimeoutCause(t.Context(), time.Millisecond, cause)
	defer cancel()
	if err = p.send(ctx, resourcePacket{}); !errors.Is(err, cause) {
		t.Fatalf("transport deadline: %v", err)
	}
	user, stop := context.WithTimeout(t.Context(), time.Millisecond)
	defer stop()
	if err = p.send(user, resourcePacket{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("caller deadline: %v", err)
	}
}

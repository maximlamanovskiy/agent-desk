package main

import (
	"agent-desk/internal/contract"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestResourceAdmission(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, status, problem, expected string
		granted                         bool
	}{
		{"allow", "running", "", "", true},
		{"busy", "busy", "", "command exit 75", false},
		{"denial", "", "forbidden", "forbidden", false},
		{"invalid", "", "invalid_request", "invalid_request", false},
		{"outage", "", "unavailable", "", false},
		{"unexpected", "waiting", "", "invalid_response", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := resourceRun{timeout: time.Second, call: func(context.Context, contract.Command) (contract.Result, error) {
				if tc.problem != "" {
					return nil, contract.Fail(tc.problem)
				}
				return contract.Result{"status": tc.status}, nil
			}}
			granted, err := r.admit(t.Context())
			if granted != tc.granted {
				t.Fatalf("granted %v, want %v", granted, tc.granted)
			}
			if err == nil && tc.expected != "" || err != nil && err.Error() != tc.expected {
				t.Fatalf("error %v, want %q", err, tc.expected)
			}
		})
	}
}

func TestResourceAbandonedWait(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := resourceRun{root: t.TempDir(), timeout: time.Second, wait: true, job: rand.Text(), call: func(context.Context, contract.Command) (contract.Result, error) {
		cancel()
		return contract.Result{"status": "running"}, nil
	}}
	if err := r.execute(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled grant: %v", err)
	}
	if _, err := os.Stat(filepath.Join(r.root, "job-"+r.job)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("reservation survived cancellation: %v", err)
	}
}

func TestResourceWaitResult(t *testing.T) {
	t.Parallel()
	r := resourceRun{root: t.TempDir(), timeout: 2 * time.Second, wait: true, job: rand.Text()}
	var calls []contract.Command
	r.call = func(_ context.Context, c contract.Command) (contract.Result, error) {
		calls = append(calls, c)
		if len(calls) == 1 {
			return contract.Result{"status": "waiting"}, nil
		}
		if c.Op == "resourceDone" {
			return nil, contract.Fail("unavailable")
		}
		return contract.Result{"status": "running"}, nil
	}
	if granted, err := r.admit(t.Context()); err != nil || !granted {
		t.Fatalf("grant %v: %v", granted, err)
	}
	if err := r.complete(t.Context(), commandExit(17)); err != nil {
		t.Fatal(err)
	}
	checkJobCalls(t, calls, r.job)
	checkFailureResult(t, r.resultPath(), r.job)
}

func checkFailureResult(t *testing.T, path, job string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var result contract.Result
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if result["job"] != job || result["exitCode"] != float64(17) || result["outcome"] != "failure" {
		t.Fatalf("result %s", raw)
	}
}

func checkJobCalls(t *testing.T, calls []contract.Command, job string) {
	t.Helper()
	if len(calls) != 3 || calls[1].Key != job || calls[1].Fields["resume"] != "true" {
		t.Fatalf("queue retry: %v", calls)
	}
	done := calls[2]
	if done.Op != "resourceDone" || done.Fields["outcome"] != "failure" || done.Key != "done-"+job {
		t.Fatalf("completion: %v", done)
	}
}

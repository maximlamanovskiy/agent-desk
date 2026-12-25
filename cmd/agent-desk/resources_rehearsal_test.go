package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

type testJob struct {
	Job, Output, Result, Dir string
	NotificationEnabled      *bool
	PID                      int
}

func TestResourcesAcrossRestart(t *testing.T) {
	t.Parallel()
	binary := os.Getenv("AGENT_DESK_TEST_BINARY")
	if binary == "" {
		t.Skip("run make integration to exercise the compiled CLI")
	}
	root, err := os.MkdirTemp("", "desk-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	r := rehearsal{T: t, binary: binary, root: root}
	stop := r.start()
	owner, other, waiter := requestID(), requestID(), requestID()
	for _, actor := range []string{owner, other, waiter} {
		r.hook(actor, "")
	}
	r.missingResource(waiter)
	r.mcp(owner, "create_resource", fields{"name": "tests", "description": "All projects"})
	if r.mcp(owner, "list_resources", fields{})["notificationEnabled"] != false {
		t.Fatal("unexpected delivery route")
	}
	r.reject(owner, "create_resource", fields{"name": "tests", "description": "Extra", "limit": 9}, "invalid_request")
	r.contains("resources", "All projects")
	r.setTestLimit(owner, "2")
	r.exerciseRunners(owner, other, waiter)
	r.hook(other, "")
	running := r.startJob(other, true)
	stop()
	stop = r.start()
	r.hookEvent(other, "", "SessionEnd")
	if r.mcp(waiter, "acquire_resource", fields{"name": "tests", "reason": "After restart"})["status"] != "busy" {
		t.Fatal("lost running command")
	}
	r.finishJob(running)
	r.checkResult(running, "success")
	r.hook(other, "")
	r.verifyCompletedJobs(other, running.Job)
	r.exerciseHold(owner, waiter, stop)
}

func (r *rehearsal) exerciseRunners(owner, other, waiter string) {
	r.Helper()
	first := r.startJob(owner, true)
	second := r.startJob(other, true)
	cmd := r.testCommand(waiter)
	cmd.Args = append(cmd.Args, "--", "/bin/true")
	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 75 {
		r.Fatalf("third command should return busy, got %v", err)
	}
	third := r.startJob(waiter, false)
	r.awaitQueue(waiter)
	r.setTestLimit(waiter, "1")
	r.finishJob(first)
	r.checkResult(first, "success")
	r.hookEvent(other, "", "SessionEnd")
	r.requireHolder(waiter, other)
	if err := syscall.Kill(second.PID, syscall.SIGKILL); err != nil {
		r.Fatal(err)
	}
	r.until("wrapper exit", func() bool {
		return errors.Is(syscall.Kill(second.PID, 0), syscall.ESRCH)
	})
	r.requireHolder(waiter, other)
	r.awaitQueue(waiter)
	r.finishJob(second)
	r.checkResult(third, "success")
	r.verifyNotice(waiter, third.Job)
}

func (r *rehearsal) exerciseHold(owner, waiter string, stop func()) {
	r.Helper()
	args := fields{"name": "tests", "reason": "Verify recovery"}
	claim := r.mcp(owner, "acquire_resource", args)
	r.mcp(owner, "publish_question", fields{"topicKey": "t", "questionKey": "q", "text": "Proceed?", "impact": "blocking"})
	r.hookEvent(owner, "", "Stop")
	if r.mcp(waiter, "acquire_resource", args)["status"] != "busy" {
		r.Fatal("Stop lost the manual hold")
	}
	stop()
	stop = r.start()
	r.contains("resources", "Verify recovery")
	job := r.startJob(waiter, false)
	r.awaitQueue(waiter)
	r.mcp(owner, "release_resource", fields{"name": "tests", "hold": claim["hold"]})
	r.checkResult(job, "success")
	r.verifyNotice(waiter, job.Job)
	r.mcp(owner, "acquire_resource", args)
	job = r.startJob(waiter, false)
	r.awaitQueue(waiter)
	r.hookEvent(owner, "", "SessionEnd")
	r.checkResult(job, "success")
	r.verifyNotice(waiter, job.Job)
	r.hook(owner, "")
	r.mcp(owner, "acquire_resource", args)
	cancelled := r.startJob(waiter, false)
	r.awaitQueue(waiter)
	r.hookEvent(waiter, "", "SessionEnd")
	r.checkResult(cancelled, "cancelled")
	r.hook(waiter, "")
	job = r.startJob(waiter, false)
	r.awaitQueue(waiter)
	stop()
	r.checkResult(job, "success")
}

func (r *rehearsal) requireHolder(actor, owner string) {
	r.Helper()
	items := r.mcp(actor, "list_resources", fields{})["resources"].([]any)
	claims := items[0].(fields)["claims"].([]any)
	if len(claims) != 2 || claims[0].(fields)["owner"] != owner || claims[0].(fields)["kind"] != "run" {
		r.Fatal("running command lost its reservation", claims)
	}
}

func (r *rehearsal) testCommand(actor string) *exec.Cmd {
	r.Helper()
	cmd := r.command(r.Context(), "run")
	cmd.Dir = r.TempDir()
	cmd.Env = append(cmd.Env, "CODEX_THREAD_ID="+actor)
	cmd.Args = append(cmd.Args, "--resource", "tests")
	return cmd
}

func (r *rehearsal) startJob(actor string, block bool) testJob {
	r.Helper()
	cmd := r.testCommand(actor)
	script := "echo started"
	if block {
		script += "; while [ ! -f done ] && [ -d \"$PWD\" ]; do sleep 0.05; done"
	}
	cmd.Args = append(cmd.Args, "--wait", "--wait-timeout", "20s", "--", "/bin/sh", "-c", script)
	out, err := cmd.Output()
	if err != nil {
		r.Fatal(err)
	}
	job := testJob{Dir: cmd.Dir}
	if err = json.Unmarshal(out, &job); err != nil {
		r.Fatal(err)
	}
	if job.NotificationEnabled == nil || *job.NotificationEnabled {
		r.Fatal("missing disabled delivery status")
	}
	if block {
		r.until("runner start", func() bool {
			body, _ := os.ReadFile(job.Output)
			return string(body) == "started\n"
		})
	}
	return job
}

func (r *rehearsal) finishJob(job testJob) {
	r.Helper()
	if err := os.WriteFile(filepath.Join(job.Dir, "done"), nil, 0600); err != nil {
		r.Fatal(err)
	}
}

func (r *rehearsal) until(label string, ready func() bool) {
	r.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if ready() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	r.Fatal("timed out waiting for " + label)
}

func (r *rehearsal) awaitQueue(actor string) {
	r.Helper()
	r.until("queued command", func() bool {
		items := r.mcp(actor, "list_resources", fields{})["resources"].([]any)
		for _, claim := range items[0].(fields)["claims"].([]any) {
			row := claim.(fields)
			if row["kind"] == "wait" && row["owner"] == actor {
				return true
			}
		}
		return false
	})
}

func (r *rehearsal) checkResult(job testJob, want string) {
	r.Helper()
	r.until("local result", func() bool {
		_, err := os.Stat(job.Result)
		return err == nil
	})
	body, err := os.ReadFile(job.Result)
	if err != nil {
		r.Fatal(err)
	}
	var result fields
	if json.Unmarshal(body, &result) != nil || result["outcome"] != want || result["job"] != job.Job {
		r.Fatalf("unexpected result %s", body)
	}
	output, err := os.ReadFile(job.Output)
	starts := 1
	if want == "cancelled" {
		starts = 0
	}
	if err != nil || bytes.Count(output, []byte("started\n")) != starts {
		r.Fatalf("expected %d starts: %s (%v)", starts, output, err)
	}
}

func (r *rehearsal) verifyNotice(actor, job string) {
	r.Helper()
	r.until("completion notice", func() bool {
		return len(r.mcp(actor, "pending", fields{})["messages"].([]any)) > 0
	})
	notice := r.message(actor, "resourceDone")
	if notice["objectId"] != job+":success" {
		r.Fatal(notice)
	}
	r.mcp(actor, "acknowledge", fields{"messageId": notice["messageId"]})
	if len(r.mcp(actor, "pending", fields{})["messages"].([]any)) != 0 {
		r.Fatal("unexpected repeat notice")
	}
}

func (r *rehearsal) setTestLimit(actor, limit string) {
	r.Helper()
	items := r.mcp(actor, "list_resources", fields{})["resources"].([]any)
	revision := fmt.Sprintf("%.0f", items[0].(fields)["revision"].(float64))
	r.post("setResourceLimit", url.Values{"name": {"tests"}, "limit": {limit}, "expectedRevision": {revision}})
}

func (r *rehearsal) verifyCompletedJobs(actor, job string) {
	r.Helper()
	r.until("completion after session end", func() bool {
		for _, message := range r.mcp(actor, "pending", fields{})["messages"].([]any) {
			if message.(fields)["objectId"] == job+":success" {
				return true
			}
		}
		return false
	})
}

func (r *rehearsal) missingResource(actor string) {
	r.Helper()
	j := r.startJob(actor, false)
	r.until("failure notice", func() bool { return len(r.mcp(actor, "pending", fields{})["messages"].([]any)) != 0 })
	notice := r.message(actor, "resourceDone")
	if notice["objectId"] != j.Job+":failure" {
		r.Fatal(notice)
	}
	output, err := os.ReadFile(j.Output)
	if err != nil || bytes.Contains(output, []byte("started")) {
		r.Fatal("rejected job launched", err)
	}
	r.mcp(actor, "acknowledge", fields{"messageId": notice["messageId"]})
}

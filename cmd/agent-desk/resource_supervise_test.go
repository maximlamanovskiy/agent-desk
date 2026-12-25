package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestResourceSupervisor(t *testing.T) {
	t.Parallel()
	binary := os.Getenv("AGENT_DESK_TEST_BINARY")
	if binary == "" {
		t.Skip("run make integration to exercise the compiled CLI")
	}
	for _, scenario := range []struct {
		name string
		run  func(*rehearsal, string)
	}{
		{"background", (*rehearsal).backgroundSignals},
		{"hangup", (*rehearsal).foregroundHangup},
		{"terminate", (*rehearsal).foregroundTerminate},
		{"failure", (*rehearsal).backgroundFailure},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			r, actor := supervisorFixture(t, binary)
			scenario.run(&r, actor)
		})
	}
}

func supervisorFixture(t *testing.T, binary string) (rehearsal, string) {
	t.Helper()
	root, err := os.MkdirTemp("", "desk-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	r := rehearsal{T: t, binary: binary, root: root}
	r.start()
	actor := requestID()
	r.hook(actor, "")
	r.mcp(actor, "create_resource", fields{"name": "tests", "description": "All projects"})
	return r, actor
}

func (r *rehearsal) backgroundSignals(actor string) {
	r.Helper()
	job := r.isolatedRunner(actor)
	if err := syscall.Kill(job.PID, syscall.SIGTERM); err != nil {
		r.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(job.Dir, "proceed"), nil, 0600); err != nil {
		r.Fatal(err)
	}
	r.until("command alive after cancellation signal", func() bool {
		body, _ := os.ReadFile(job.Output)
		return string(body) == "started\nactive\n"
	})
	if err := syscall.Kill(job.PID, syscall.SIGKILL); err != nil {
		r.Fatal(err)
	}
	if r.mcp(actor, "list_resources", fields{})["resources"].([]any)[0].(fields)["used"] != float64(1) {
		r.Fatal("command lost its place")
	}
	r.finishJob(job)
	r.checkResult(job, "success")
	r.verifyNotice(actor, job.Job)
}

func (r *rehearsal) foreground(actor, trap string) *exec.Cmd {
	r.Helper()
	cmd := r.testCommand(actor)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Args = append(cmd.Args, "--", "/bin/sh", "-c", trap+`
 : > ready
 while [ -d "$PWD" ] && [ ! -f done ]; do sleep 0.05; done`)
	if err := cmd.Start(); err != nil {
		r.Fatal(err)
	}
	r.until("foreground start", func() bool { _, err := os.Stat(filepath.Join(cmd.Dir, "ready")); return err == nil })
	return cmd
}

func (r *rehearsal) foregroundHangup(actor string) {
	r.Helper()
	cmd := r.foreground(actor, "trap ': > survived' HUP")
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGHUP); err != nil {
		r.Fatal(err)
	}
	r.until("child handled HUP", func() bool { _, err := os.Stat(filepath.Join(cmd.Dir, "survived")); return err == nil })
	if r.mcp(actor, "list_resources", fields{})["resources"].([]any)[0].(fields)["used"] != float64(1) {
		r.Fatal("lost the surviving command's place on terminal hangup")
	}
	r.finishJob(testJob{Dir: cmd.Dir})
	_ = cmd.Wait()
	r.until("foreground exit", func() bool {
		return r.mcp(actor, "list_resources", fields{})["resources"].([]any)[0].(fields)["used"] == float64(0)
	})
}

func (r *rehearsal) foregroundTerminate(actor string) {
	r.Helper()
	cmd := r.foreground(actor, "trap 'exit 0' TERM")
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		r.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		r.Fatalf("command handled SIGTERM successfully but wrapper returned %v", err)
	}
}

func (r *rehearsal) backgroundFailure(actor string) {
	r.Helper()
	cmd := r.testCommand(actor)
	cmd.Args = append(cmd.Args, "--wait", "--", "/bin/sh", "-c", "exit 17")
	out, err := cmd.Output()
	if err != nil {
		r.Fatal(err)
	}
	var job testJob
	if err = json.Unmarshal(out, &job); err != nil {
		r.Fatal(err)
	}
	r.until("failed command result", func() bool { _, err := os.Stat(job.Result); return err == nil })
	checkFailureResult(r.T, job.Result, job.Job)
}

func (r *rehearsal) isolatedRunner(actor string) testJob {
	r.Helper()
	cmd := r.testCommand(actor)
	script := `if [ -f /dev/fd/3 ]; then exit 42; fi
 exec 3>&-
 echo started
 while [ ! -f proceed ] && [ -d "$PWD" ]; do sleep 0.05; done
 echo active
 while [ ! -f done ] && [ -d "$PWD" ]; do sleep 0.05; done`
	cmd.Args = append(cmd.Args, "--wait", "--", "/bin/sh", "-c", script)
	out, err := cmd.Output()
	if err != nil {
		r.Fatal(err)
	}
	job := testJob{Dir: cmd.Dir}
	if err = json.Unmarshal(out, &job); err != nil {
		r.Fatal(err)
	}
	r.until("command start", func() bool {
		body, _ := os.ReadFile(job.Output)
		return string(body) == "started\n"
	})
	return job
}

package main

import (
	"agent-desk/internal/contract"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func (r resourceRun) detach(ctx context.Context, args []string) error {
	status, err := r.call(ctx, contract.Command{Op: "resourceStatus", Actor: r.actor})
	if err != nil && err.Error() != "unavailable" {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	path := filepath.Join(r.root, "output-"+r.job)
	output, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer output.Close()
	cmd := exec.Command(exe, append([]string{"run-wait", r.job}, args...)...)
	cmd.Stdout, cmd.Stderr = output, output
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("start resource waiter: %w", err)
	}
	pid := cmd.Process.Pid
	if err = cmd.Process.Release(); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(contract.Result{"notificationEnabled": status["notificationEnabled"] == true, "job": r.job, "pid": pid, "output": path, "result": r.resultPath()})
}

func (r resourceRun) resultPath() string {
	return filepath.Join(r.root, "result-"+r.job+".json")
}

func (r resourceRun) complete(ctx context.Context, err error) error {
	outcome, code := resourceOutcome(err)
	if err != nil {
		fmt.Fprintln(os.Stderr, "agent-desk:", err)
	}
	saveErr := r.saveResult(contract.Result{"job": r.job, "owner": r.actor, "outcome": outcome, "exitCode": code})
	_, notifyErr := r.call(context.WithoutCancel(ctx), contract.Command{Actor: r.actor, Op: "resourceDone", Key: "done-" + r.job, Fields: map[string]string{"job": r.job, "outcome": outcome}})
	if notifyErr != nil {
		fmt.Fprintln(os.Stderr, "agent-desk: completion notification", r.job, safe(notifyErr))
	}
	return saveErr
}

func (r resourceRun) saveResult(result contract.Result) error {
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	path := r.resultPath()
	if err = os.WriteFile(path+".tmp", raw, 0600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func resourceOutcome(err error) (string, int) {
	var exit commandExit
	switch {
	case err == nil:
		return "success", 0
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout", 124
	case errors.Is(err, context.Canceled), err.Error() == "forbidden":
		return "cancelled", 125
	case errors.As(err, &exit):
		return "failure", int(exit)
	default:
		return "failure", 1
	}
}

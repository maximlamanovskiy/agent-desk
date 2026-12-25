package main

import (
	"agent-desk/internal/contract"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

func runnerCommand(mode string) bool {
	return mode == "run" || mode == "run-wait" || mode == "run-supervise"
}

func (r resourceRun) worker(ctx context.Context, mode string) error {
	if mode == "run-supervise" {
		return r.supervise(ctx)
	}
	if !r.wait {
		return contract.Fail("invalid_request")
	}
	if err := r.execute(ctx); err != nil {
		return r.complete(ctx, err)
	}
	return nil
}

func (r resourceRun) launch(ctx context.Context, f *os.File) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{"run-supervise", r.job, "--resource", r.name}
	if r.wait {
		args = append(args, "--wait")
	}
	args = append(args, "--")
	cmd := r.localCommand(ctx, exe, append(args, r.command...))
	cmd.ExtraFiles = []*os.File{f}
	if r.wait {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	}
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("start resource supervisor: %w", err)
	}
	_ = f.Close()
	err = cmd.Wait()
	if r.wait {
		return nil
	}
	return processOutcome(cmd, err)
}

func (r resourceRun) supervise(ctx context.Context) error {
	file := os.NewFile(3, "resource lock")
	if file == nil {
		return contract.Fail("invalid_request")
	}
	syscall.CloseOnExec(3)
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return contract.Fail("invalid_request")
	}
	hangup := make(chan os.Signal, 1)
	signal.Notify(hangup, syscall.SIGHUP)
	defer signal.Stop(hangup)
	cmd := r.localCommand(ctx, r.command[0], r.command[1:])
	err = processOutcome(cmd, cmd.Run())
	_ = file.Close()
	if r.wait {
		return r.complete(ctx, err)
	}
	return err
}

func (r resourceRun) localCommand(ctx context.Context, exe string, args []string) *exec.Cmd {
	if r.wait {
		ctx = context.WithoutCancel(ctx)
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	return cmd
}

func processOutcome(cmd *exec.Cmd, err error) error {
	if err == nil || cmd.ProcessState != nil && cmd.ProcessState.Success() {
		return nil
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return fmt.Errorf("start resource command: %w", err)
	}
	if code := exit.ExitCode(); code >= 0 {
		return commandExit(code)
	}
	return commandExit(128 + exit.Sys().(syscall.WaitStatus).Signal())
}

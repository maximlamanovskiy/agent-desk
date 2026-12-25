package main

import (
	"agent-desk/internal/contract"
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"syscall"
	"time"
)

type commandExit int

func (e commandExit) Error() string { return "command exit " + strconv.Itoa(int(e)) }

type resourceRun struct {
	root, name, job, actor string
	command                []string
	wait                   bool
	timeout                time.Duration
	call                   func(context.Context, contract.Command) (contract.Result, error)
}

var runnerID = regexp.MustCompile(`^[A-Z2-7]{26}$`)
var runnerThread = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var resourceName = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

func runResource(ctx context.Context, jobs string, args []string) error {
	r := resourceRun{root: jobs, job: rand.Text(), actor: os.Getenv("CODEX_THREAD_ID"), call: resourcePipe(jobs).call}
	if !runnerThread.MatchString(r.actor) {
		return errors.New("run requires CODEX_THREAD_ID")
	}
	mode := args[0]
	if mode != "run" {
		if len(args) < 2 || !runnerID.MatchString(args[1]) {
			return contract.Fail("invalid_request")
		}
		r.job = args[1]
		args = args[1:]
	}
	if err := r.parse(args[1:]); err != nil {
		return err
	}
	if mode != "run" {
		return r.worker(ctx, mode)
	}
	if r.wait {
		return r.detach(ctx, args[1:])
	}
	return r.execute(ctx)
}

func (r *resourceRun) parse(args []string) error {
	sep := slices.Index(args, "--")
	if sep < 0 || sep+1 >= len(args) {
		return contract.Fail("invalid_request")
	}
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&r.name, "resource", "", "")
	fs.BoolVar(&r.wait, "wait", false, "")
	fs.DurationVar(&r.timeout, "wait-timeout", 30*time.Minute, "")
	if fs.Parse(args[:sep]) != nil || fs.NArg() != 0 || !resourceName.MatchString(r.name) || r.timeout <= 0 {
		return contract.Fail("invalid_request")
	}
	r.command = args[sep+1:]
	if r.command[0] == "" {
		return contract.Fail("invalid_request")
	}
	return nil
}

func (r resourceRun) execute(ctx context.Context) error {
	path := filepath.Join(r.root, "job-"+r.job)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	granted, err := r.admit(ctx)
	if !granted || err != nil {
		if removeErr := os.Remove(path); removeErr != nil && !os.IsNotExist(removeErr) {
			return removeErr
		}
		if err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "agent-desk: unavailable, running without a limit")
		return r.launch(ctx, f)
	}
	return r.launch(ctx, f)
}

func (r resourceRun) request() contract.Command {
	mode := "try"
	if r.wait {
		mode = "wait"
	}
	return contract.Command{Actor: r.actor, Op: "resourceRun", Key: r.job, Fields: map[string]string{"job": r.job, "name": r.name, "mode": mode}}
}

func (r resourceRun) admit(ctx context.Context) (bool, error) {
	req := r.request()
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	for {
		response, err := r.call(ctx, req)
		if err := waitStatus(ctx); err != nil {
			return false, err
		}
		if err != nil {
			return false, admissionError(err)
		}
		if r.wait && response["status"] == "waiting" {
			req.Fields["resume"] = "true"
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			case <-time.After(500 * time.Millisecond):
				continue
			}
		}
		return admission(response)
	}
}

func admissionError(err error) error {
	if err.Error() == "unavailable" {
		return nil
	}
	return err
}

func admission(result contract.Result) (bool, error) {
	switch result["status"] {
	case "running":
		return true, nil
	case "busy":
		fmt.Fprintln(os.Stderr, "agent-desk: resource busy")
		return false, commandExit(75)
	default:
		return false, contract.Fail("invalid_response")
	}
}

func waitStatus(ctx context.Context) error {
	if end, ok := ctx.Deadline(); ok && !time.Now().Before(end) {
		return context.DeadlineExceeded
	}
	return ctx.Err()
}

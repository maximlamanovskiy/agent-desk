package main

import (
	"agent-desk/internal/contract"
	"context"
	"errors"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func listenResources(root string) (int, error) {
	path := filepath.Join(root, "requests")
	if err := unix.Mkfifo(path, 0600); err != nil && !errors.Is(err, unix.EEXIST) {
		return -1, err
	}
	return openPipe(path, unix.O_RDWR)
}

func (h handler) serveResources(ctx context.Context, fd int) error {
	for ctx.Err() == nil {
		var p resourcePacket
		if err := readPacket(ctx, fd, &p); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if errors.Is(err, unix.EBADF) {
				return err
			}
			continue
		}
		if runnerID.MatchString(p.Reply) {
			h.respondResource(ctx, p)
		}
	}
	return nil
}

func (h handler) respondResource(ctx context.Context, p resourcePacket) {
	fd, err := openPipe(filepath.Join(h.desk.Profile, p.Reply), unix.O_WRONLY)
	if err != nil {
		return
	}
	defer unix.Close(fd)
	result, err := h.runnerRequest(ctx, p.Request)
	response := reply{Result: result}
	if err != nil {
		response = reply{Error: safe(err)}
	}
	_ = writePacket(fd, response)
}

func (h handler) runnerRequest(ctx context.Context, c contract.Command) (contract.Result, error) {
	if !runnerThread.MatchString(c.Actor) {
		return nil, contract.Fail("forbidden")
	}
	switch c.Op {
	case "resourceStatus":
		return contract.Result{"notificationEnabled": h.desk.Runtime.Agent.Enabled()}, nil
	case "resourceRun", "resourceDone":
		return h.desk.Call(ctx, c)
	}
	return nil, contract.Fail("forbidden")
}

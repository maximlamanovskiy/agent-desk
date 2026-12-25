package main

import (
	"agent-desk/internal/contract"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

const pipeSize = 512

type resourcePipe string

type resourcePacket struct {
	Reply   string
	Request contract.Command
}

func resourceRoot(profile string) (string, error) {
	dir, err := filepath.EvalSymlinks(profile)
	if errors.Is(err, os.ErrNotExist) {
		dir = profile
	} else if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(dir))
	root := filepath.Join("/tmp", fmt.Sprintf("agent-desk-%d-%x", os.Getuid(), sum[:16]))
	return root, prepareDirectory(root)
}

func openPipe(path string, flags int) (int, error) {
	fd, err := unix.Open(path, flags|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, err
	}
	var st unix.Stat_t
	if err = unix.Fstat(fd, &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFIFO || st.Uid != uint32(os.Getuid()) {
		unix.Close(fd)
		return -1, contract.Fail("invalid_pipe")
	}
	return fd, nil
}

func (p resourcePipe) call(ctx context.Context, c contract.Command) (contract.Result, error) {
	id := rand.Text()
	path := filepath.Join(string(p), id)
	if err := unix.Mkfifo(path, 0600); err != nil {
		return nil, err
	}
	defer os.Remove(path)
	fd, err := openPipe(path, unix.O_RDWR)
	if err != nil {
		return nil, err
	}
	defer unix.Close(fd)
	ctx, cancel := context.WithTimeoutCause(ctx, 8*time.Second, contract.Fail("unavailable"))
	defer cancel()
	if err = p.send(ctx, resourcePacket{Reply: id, Request: c}); err != nil {
		return nil, err
	}
	var res reply
	if err = readPacket(ctx, fd, &res); err != nil {
		return nil, err
	}
	if res.Error != "" {
		return nil, contract.Fail(res.Error)
	}
	return res.Result, nil
}

func (p resourcePipe) send(ctx context.Context, req resourcePacket) error {
	fd, err := openPipe(filepath.Join(string(p), "requests"), unix.O_WRONLY)
	if errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ENXIO) {
		return contract.Fail("unavailable")
	}
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	for {
		err = writePacket(fd, req)
		if !errors.Is(err, unix.EAGAIN) {
			return err
		}
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func writePacket(fd int, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil || len(raw) > pipeSize {
		return contract.Fail("invalid_request")
	}
	var packet [pipeSize]byte
	copy(packet[:], raw)
	n, err := unix.Write(fd, packet[:])
	if errors.Is(err, unix.EPIPE) {
		return contract.Fail("unavailable")
	}
	if err != nil {
		return err
	}
	if n != pipeSize {
		return contract.Fail("short_write")
	}
	return nil
}

func readPacket(ctx context.Context, fd int, out any) error {
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	for ctx.Err() == nil {
		n, err := unix.Poll(fds, 100)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return err
		}
		if n > 0 {
			return decodePacket(fd, out)
		}
	}
	return context.Cause(ctx)
}

func decodePacket(fd int, out any) error {
	var packet [pipeSize]byte
	n, err := unix.Read(fd, packet[:])
	if err != nil {
		return err
	}
	if n != pipeSize {
		return contract.Fail("invalid_request")
	}
	return json.Unmarshal(bytes.TrimRight(packet[:], "\x00"), out)
}

package main

import (
	"agent-desk/internal/codex"
	"agent-desk/internal/composition"
	"agent-desk/internal/contract"
	"agent-desk/internal/platform"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

func main() {
	mask := syscall.Umask(0077)
	if len(os.Args) > 1 && runnerCommand(os.Args[1]) {
		syscall.Umask(mask)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		var exit commandExit
		if errors.As(err, &exit) {
			os.Exit(int(exit))
		}
		fmt.Fprintln(os.Stderr, "agent-desk:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("serve | status | doctor | run --resource NAME [--wait] -- COMMAND | open [questions|assignments|resources] | overlay [section] | import DIR | mcp | hook | " + serviceCommand)
	}
	root, err := profilePath()
	if err != nil {
		return err
	}
	if runnerCommand(args[0]) {
		jobs, err := resourceRoot(root)
		if err != nil {
			return err
		}
		return runResource(ctx, jobs, args)
	}
	return deskCommand(ctx, root, args)
}
func deskCommand(ctx context.Context, root string, args []string) error {
	if err := prepareDirectory(root); err != nil {
		return err
	}
	client := socket(filepath.Join(root, "desk.sock"))
	switch args[0] {
	case "serve":
		return serve(ctx, root, client)
	case "import":
		return migrate(ctx, root, args)
	case "open", "overlay":
		return show(ctx, client, args)
	case serviceCommand:
		return serviceDefinition(root)
	default:
		return adapter(ctx, client, args)
	}
}
func adapter(ctx context.Context, s socket, args []string) error {
	switch args[0] {
	case "mcp":
		return codex.MCP(ctx, s.call, location())
	case "hook":
		return codex.HookWithLocation(ctx, s.call, location())
	case "doctor":
		return codex.DoctorWithHosts(ctx, s.call, diagnostics())
	case "status":
		r, err := s.call(ctx, contract.Command{Op: "status"})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(r)
	}
	return errors.New("unknown command")
}
func profilePath() (string, error) {
	dir := os.Getenv("AGENT_DESK_PROFILE")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = platform.DataDir(home)
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("profile path must be absolute")
	}
	return filepath.Clean(dir), nil
}
func prepareDirectory(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !private(info) {
		return errors.New("private profile directory required (0700)")
	}
	return nil
}
func private(info os.FileInfo) bool {
	return info.IsDir() && info.Mode().Perm()&0077 == 0 && info.Sys().(*syscall.Stat_t).Uid == uint32(os.Getuid())
}
func lock(dir string) (*os.File, error) {
	f, e := os.OpenFile(filepath.Join(dir, "service.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		_ = f.Close()
		return nil, errors.New("profile already in use")
	}
	return f, nil
}
func migrate(ctx context.Context, dir string, args []string) error {
	if len(args) != 2 {
		return errors.New("import requires a directory with snapshots")
	}
	from, e := filepath.Abs(args[1])
	if e != nil {
		return e
	}
	guard, e := lock(dir)
	if e != nil {
		return e
	}
	defer guard.Close()
	db, e := composition.Open(ctx, dir)
	if e != nil {
		return e
	}
	defer db.Close()
	result, e := composition.Import(ctx, db, from)
	if e != nil {
		return fmt.Errorf("verify snapshot and empty destination: %w", e)
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}

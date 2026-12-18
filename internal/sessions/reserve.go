package sessions

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"agent-desk/internal/contract"
)

func Reserve(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if c.Actor == "" || c.Actor == "user" || c.Op != "assign" || c.Fields["assignmentId"] == "" {
		return nil, contract.Fail("forbidden")
	}
	return reserve(ctx, tx, c)
}

func reserve(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	mode := os.Getenv("AGENT_DESK_LAUNCH")
	if mode != "dry" && mode != "agterm" {
		return nil, contract.Fail("launch_disabled")
	}
	if mode == "agterm" {
		return routedLaunch(ctx, tx, c)
	}
	return createLaunch(ctx, tx, c)
}

func createLaunch(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	f := c.Fields
	cwd, err := directory(f["cwd"])
	if err != nil {
		return nil, err
	}
	var assignment any
	name := "Codex · диспетчер"
	if c.Op == "assign" {
		assignment = f["assignmentId"]
		name = "Codex · исполнитель"
	}
	if strings.TrimSpace(f["name"]) != "" {
		name = f["name"]
	}
	id := uuid()
	mode := launchMode()
	_, err = tx.ExecContext(ctx, "INSERT INTO desk_launches(id,mode,owner,assignment,cwd,name,detail) VALUES(?,?,?,?,?,?,'reserved')", id, mode, c.Actor, assignment, cwd, name)
	if err != nil {
		return nil, err
	}
	return contract.Result{"operationId": id, "status": "pending", "detail": "reserved"}, nil
}

func uuid() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func launchMode() string {
	if os.Getenv("AGENT_DESK_LAUNCH") == "agterm" {
		return "agterm"
	}
	return "dry"
}

func directory(path string) (string, error) {
	if strings.HasPrefix(path, "~/") {
		path = filepath.Join(os.Getenv("HOME"), path[2:])
	}
	cwd, err := filepath.EvalSymlinks(path)
	if err != nil || !filepath.IsAbs(cwd) {
		return "", contract.Fail("invalid_request")
	}
	info, err := os.Stat(cwd)
	if err != nil || !info.IsDir() {
		return "", contract.Fail("invalid_request")
	}
	if launchMode() == "agterm" && !permitted(cwd) {
		return "", contract.Fail("cwd_denied")
	}
	return cwd, nil
}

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
	"agent-desk/internal/host"
)

func createLaunch(ctx context.Context, tx *sql.Tx, c contract.Command, entry host.Entry) (contract.Result, error) {
	f := c.Fields
	cwd, err := directory(f["cwd"], entry.Simulation)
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

	_, err = tx.ExecContext(ctx, "INSERT INTO desk_launches(id,mode,owner,assignment,cwd,name,detail) VALUES(?,?,?,?,?,?,'reserved')", id, entry.ID, c.Actor, assignment, cwd, name)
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
func directory(path string, simulation bool) (string, error) {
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
	if !simulation && !permitted(cwd) {
		return "", contract.Fail("cwd_denied")
	}
	return cwd, nil
}

func (rt Runtime) Reserve(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	e, target, err := rt.route(ctx, tx, c)
	if err != nil {
		return nil, err
	}
	r, err := createLaunch(ctx, tx, c, e)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO desk_routes(kind,id,host,target) VALUES('launch',?,?,?)", r["operationId"], e.ID, target)
	return r, err
}

package assignments

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"agent-desk/internal/assignments/models"
	"agent-desk/internal/contract"
)

const Schema = `
CREATE TABLE IF NOT EXISTS dispatchers(id TEXT PRIMARY KEY);
CREATE TABLE IF NOT EXISTS assignment_pins(worker TEXT PRIMARY KEY, dispatcher TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS assignment_grants(worker TEXT, dispatcher TEXT, id TEXT, PRIMARY KEY(worker,dispatcher,id));
CREATE TABLE IF NOT EXISTS pin_requests(
 ref TEXT NOT NULL,dispatcher TEXT NOT NULL,generation INTEGER NOT NULL,worker TEXT NOT NULL,
 worker_generation INTEGER NOT NULL,expires INTEGER NOT NULL, PRIMARY KEY(worker,dispatcher));
CREATE TRIGGER IF NOT EXISTS invalidate_pin_request AFTER INSERT ON assignment_pins BEGIN
 UPDATE pin_requests SET worker_generation=-1 WHERE worker=NEW.worker;
END;
CREATE TABLE IF NOT EXISTS assignment_tasks(id TEXT PRIMARY KEY, dispatcher TEXT NOT NULL, quota INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS assignment_reports(id TEXT, revision INTEGER, snapshot TEXT NOT NULL, PRIMARY KEY(id,revision));
CREATE TRIGGER IF NOT EXISTS invalidate_assigned_request AFTER INSERT ON assignment_reports BEGIN
 UPDATE pin_requests SET worker_generation=-1 WHERE worker IN (NEW.snapshot->>'Worker',NEW.snapshot->>'Successor');
END;
CREATE VIEW IF NOT EXISTS assignment_latest AS
 SELECT r.id,r.revision,r.snapshot,
 snapshot->>'Dispatcher' dispatcher, snapshot->>'Worker' worker,
 snapshot->>'Successor' successor,snapshot->>'TaskID' task,
 snapshot->>'Stage' NOT IN ('accepted','cancelled','failed') active
 FROM assignment_reports r WHERE r.revision=(SELECT max(revision) FROM assignment_reports WHERE id=r.id);
`

const (
	reserved         = "reserved"
	prepared         = "prepared"
	delivered        = "delivered"
	working          = "working"
	review           = "review"
	awaitingDecision = "awaiting_decision"
	accepted         = "accepted"
	cancelling       = "cancelling"
	cancelled        = "cancelled"
	failed           = "failed"
)

func Apply(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if strings.TrimSpace(c.Actor) == "" {
		return nil, contract.Fail("forbidden")
	}
	switch c.Op {
	case "assignments":
		return list(ctx, tx, c)
	case "pin", "detach", "grant":
		return link(ctx, tx, c)
	case "assign":
		return assign(ctx, tx, c)
	default:
		return update(ctx, tx, c)
	}
}

func required(fields map[string]string, names ...string) bool {
	for _, name := range names {
		if strings.TrimSpace(fields[name]) == "" {
			return false
		}
	}
	return true
}

func exists(ctx context.Context, tx *sql.Tx, q string, args ...any) (bool, error) {
	var found bool
	err := tx.QueryRowContext(ctx, q, args...).Scan(&found)
	return found, err
}

func read(ctx context.Context, tx *sql.Tx, id string) (models.Assignment, error) {
	var a models.Assignment
	var raw string
	err := tx.QueryRowContext(ctx, "SELECT snapshot FROM assignment_latest WHERE id=?", id).Scan(&raw)
	if err == sql.ErrNoRows {
		return a, contract.Fail("not_found")
	}
	if err != nil {
		return a, err
	}
	err = json.Unmarshal([]byte(raw), &a)
	return a, err
}

func save(ctx context.Context, tx *sql.Tx, a models.Assignment, notify string) (contract.Result, error) {
	a.Revision++
	a.Created = time.Now().UTC().Format(time.RFC3339Nano)
	raw, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO assignment_reports VALUES (?,?,?)", a.ID, a.Revision, string(raw)); err != nil {
		return nil, err
	}
	result := contract.Result(view(a))
	if notify != "" {
		result["notifyThread"] = notify
	}
	return result, nil
}

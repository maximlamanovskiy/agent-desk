package composition

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/messaging"
	"agent-desk/internal/sessions"
	"agent-desk/internal/storage"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"maps"
	"strings"
)

type Desk struct {
	Profile           string
	RenameThread      func(context.Context, string, string) error
	Runtime           sessions.Runtime
	inputs            inputs
	DB                *sql.DB
	RequireConnection bool
	Refresh           func()
	ReadOnly          bool
}

func (d *Desk) Call(ctx context.Context, c contract.Command) (contract.Result, error) {
	if c.Op == "renameSession" {
		return d.renameThread(ctx, c)
	}
	if c.Op == "focusSession" {
		return d.focus(ctx, c)
	}
	c = d.prepare(c)
	return d.process(ctx, c)
}
func (d *Desk) prepare(c contract.Command) contract.Command {
	if c.Op == "observe" {
		d.inputs.remember(c)
		delete(c.Fields, "prompt")
		delete(c.Fields, "text")
	}
	if c.Fields == nil {
		c.Fields = map[string]string{}
	}
	return c
}
func (d *Desk) process(ctx context.Context, c contract.Command) (contract.Result, error) {
	if err := validate(c); err != nil {
		return nil, err
	}
	tx, e := d.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer func() { _ = tx.Rollback() }()
	if e = d.authorize(ctx, tx, c); e != nil {
		return nil, e
	}
	if isQuery(c.Op) {
		return d.query(ctx, tx, c)
	}
	if d.ReadOnly {
		return nil, contract.Fail("forbidden")
	}
	result, e := d.mutate(ctx, tx, c)
	if e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	d.refresh(c, result)
	return result, nil
}
func (d *Desk) authorize(ctx context.Context, tx *sql.Tx, c contract.Command) error {
	if c.Op == "resourceDone" || !d.RequireConnection || c.Actor == "user" || c.Op == "observe" {
		return nil
	}
	if c.Op == "acquireResource" || c.Op == "releaseResource" {
		return d.checkResourceConnection(ctx, tx, c)
	}
	return sessions.Connected(ctx, tx, c.Actor)
}
func (d *Desk) refresh(c contract.Command, result contract.Result) {
	if c.Op == "resourceRun" && result["changed"] != true {
		return
	}
	if d.Refresh != nil && c.Op != "previewCleanup" {
		d.Refresh()
	}
}
func isQuery(op string) bool {
	switch op {
	case "resources", "independent", "ownership", "receipts", "storage", "questions", "assignments", "sessions", "pending", "deliveries", "operation", "check_answers", "status":
		return true
	}
	return false
}
func validate(c contract.Command) error {
	if c.Actor == "" || len(c.Actor) > 256 || len(c.Key) > 512 {
		return contract.Fail("invalid_request")
	}
	return checkFields(c)
}
func checkFields(c contract.Command) error {
	for _, v := range c.Fields {
		if len(v) > 65536 || contract.Sensitive(v) {
			return contract.Fail("invalid_request")
		}
	}

	if strings.TrimSpace(c.Key) == "" && !isQuery(c.Op) && c.Op != "previewCleanup" {
		return contract.Fail("invalid_request")
	}
	return nil
}
func (d *Desk) execute(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {

	switch c.Op {
	case "observe":
		return d.observe(ctx, tx, c)
	case "previewCleanup", "resourceRun":
		return d.dispatch(ctx, tx, c)
	}
	raw, e := json.Marshal(c)
	if e != nil {
		return nil, e
	}
	hash := sha256.Sum256(raw)
	result, e := replay(ctx, tx, c, hash[:])
	if e != sql.ErrNoRows {
		return result, e
	}
	c.Fields = maps.Clone(c.Fields)
	delete(c.Fields, "confirmedChat")
	if _, confirm := c.Fields["chatCandidate"]; confirm {
		if !d.inputs.confirmed(c) {
			return nil, contract.Fail("confirmation_required")
		}
		c.Fields["confirmedChat"] = "true"
	}
	result, e = d.dispatch(ctx, tx, c)
	if e != nil {
		return nil, e
	}
	return result, persist(ctx, tx, c, record{result, hash})
}

type record struct {
	result contract.Result
	hash   [32]byte
}

func persist(ctx context.Context, tx *sql.Tx, c contract.Command, r record) error {
	result, hash := r.result, r.hash
	var e error
	if e = messaging.Enqueue(ctx, tx, c.Op, result); e != nil {
		return e
	}
	if e = storage.Record(ctx, tx, c.Op); e != nil {
		return e
	}
	raw, e := json.Marshal(result)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO requests VALUES(?,?,?,?)", c.Actor, c.Key, hash[:], string(raw))
	return e
}
func replay(ctx context.Context, tx *sql.Tx, c contract.Command, digest []byte) (contract.Result, error) {
	var raw string
	var matches bool
	e := tx.QueryRowContext(ctx, "SELECT result,digest=? FROM requests WHERE actor=? AND key=?", digest, c.Actor, c.Key).Scan(&raw, &matches)
	if e != nil {
		return nil, e
	}
	if !matches {
		return nil, contract.Fail("duplicate_key")
	}
	var result contract.Result
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	if e = decoder.Decode(&result); e == nil {
		e = checkReplay(ctx, tx, c, result)
	}
	return result, e
}

func (d *Desk) mutate(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if c.Op == "chatAnswer" {
		return d.inputs.link(ctx, tx, c)
	}
	return d.execute(ctx, tx, c)
}
func (d *Desk) observe(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	delete(c.Fields, "serviceNotice")
	if id := c.Fields["notice"]; id != "" {
		var known bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM notices WHERE id=? AND target=? AND attempts>0)", id, c.Actor).Scan(&known); err != nil {
			return nil, err
		}
		if known {
			c.Fields["serviceNotice"] = "yes"
		}
	}
	result, e := d.dispatch(ctx, tx, c)
	if e != nil {
		return nil, e
	}
	if e = messaging.Enqueue(ctx, tx, c.Op, result); e != nil {
		return nil, e
	}
	return result, storage.Record(ctx, tx, c.Op)
}

func (d *Desk) query(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if c.Op == "status" {
		return contract.Result{"version": "1", "available": true}, nil
	}
	r, e := d.dispatch(ctx, tx, c)
	d.inputs.mark(c, r)
	return r, e
}

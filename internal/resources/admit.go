package resources

import (
	"agent-desk/internal/contract"
	"context"
	"crypto/rand"
	"database/sql"
)

func (s Scope) admit(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if s.Open[c.Actor] == 0 {
		return nil, contract.Fail("forbidden")
	}
	if _, err := detail(ctx, tx, c.Fields["name"]); err != nil {
		return nil, err
	}
	if c.Op == "acquireResource" {
		return s.manual(ctx, tx, c)
	}
	return s.runner(ctx, tx, c)
}

func (s Scope) manual(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	name, reason := c.Fields["name"], c.Fields["reason"]
	if !validText(reason) || len(c.Fields) != 2 {
		return nil, contract.Fail("invalid_request")
	}
	var id string
	err := tx.QueryRowContext(ctx, "SELECT id FROM resource_claims WHERE name=? AND owner=? AND kind='manual'", name, c.Actor).Scan(&id)
	if err == nil {
		return contract.Result{"status": "running", "hold": id}, nil
	}
	if err != sql.ErrNoRows {
		return nil, err
	}
	available, err := free(ctx, tx, name)
	if err != nil || !available {
		return contract.Result{"status": "busy"}, err
	}
	id = rand.Text()
	_, err = tx.ExecContext(ctx, "INSERT INTO resource_claims(id,name,owner,generation,kind,reason) VALUES(?,?,?,?,'manual',?)", id, name, c.Actor, s.Open[c.Actor], reason)
	return contract.Result{"status": "running", "hold": id}, err
}

func free(ctx context.Context, tx *sql.Tx, name string) (bool, error) {
	var available bool
	err := tx.QueryRowContext(ctx, `SELECT capacity>(SELECT count(*) FROM resource_claims WHERE name=?1 AND kind IN ('manual','run'))
 AND NOT EXISTS(SELECT 1 FROM resource_claims WHERE name=?1 AND kind='wait') FROM resources WHERE name=?1`, name).Scan(&available)
	return available, err
}

func (s Scope) runner(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	job, name := c.Fields["job"], c.Fields["name"]
	if !validRun(c) {
		return nil, contract.Fail("invalid_request")
	}
	if !s.locked(job) {
		return nil, contract.Fail("invalid_request")
	}
	var kind string
	err := tx.QueryRowContext(ctx, "SELECT kind FROM resource_claims WHERE id=? AND name=? AND owner=? AND generation=?", job, name, c.Actor, s.Open[c.Actor]).Scan(&kind)
	if err == sql.ErrNoRows {
		return s.enqueue(ctx, tx, c)
	}
	if err != nil {
		return nil, err
	}
	if kind == "run" {
		return contract.Result{"status": "running"}, nil
	}
	if kind != "wait" {
		return nil, contract.Fail("forbidden")
	}
	return promote(ctx, tx, job)
}

func (s Scope) enqueue(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if c.Fields["resume"] != "" {
		return nil, contract.Fail("forbidden")
	}
	name := c.Fields["name"]
	available, err := free(ctx, tx, name)
	if err != nil {
		return nil, err
	}
	kind, status := "run", "running"
	if !available {
		if c.Fields["mode"] == "try" {
			return contract.Result{"status": "busy"}, nil
		}
		kind, status = "wait", "waiting"
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO resource_claims(id,name,owner,generation,kind,reason) VALUES(?,?,?,?,?,'')`, c.Key, name, c.Actor, s.Open[c.Actor], kind)
	if err == nil && c.Fields["mode"] == "wait" {
		_, err = tx.ExecContext(ctx, "INSERT INTO resource_jobs(job,owner) VALUES(?,?)", c.Key, c.Actor)
	}
	return contract.Result{"status": status, "changed": true}, err
}

func promote(ctx context.Context, tx *sql.Tx, job string) (contract.Result, error) {
	r, err := tx.ExecContext(ctx, `UPDATE resource_claims AS q SET kind='run',started=unixepoch() WHERE id=?
 AND seq=(SELECT min(seq) FROM resource_claims WHERE name=q.name AND kind='wait')
 AND (SELECT count(*) FROM resource_claims WHERE name=q.name AND kind IN ('manual','run'))<(SELECT capacity FROM resources WHERE name=q.name)`, job)
	if err != nil {
		return nil, err
	}
	n, err := r.RowsAffected()
	if n == 0 {
		return contract.Result{"status": "waiting"}, err
	}
	return contract.Result{"status": "running", "changed": true}, err
}

func release(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	r, err := tx.ExecContext(ctx, "DELETE FROM resource_claims WHERE id=? AND name=? AND owner=? AND kind='manual'", c.Fields["hold"], c.Fields["name"], c.Actor)
	if err != nil {
		return nil, err
	}
	n, err := r.RowsAffected()
	if n == 0 {
		return nil, contract.Fail("not_found")
	}
	return contract.Result{"released": true}, err
}

func validRun(c contract.Command) bool {
	mode := c.Fields["mode"]
	return c.Fields["job"] == c.Key && validJob.MatchString(c.Key) && (mode == "try" || mode == "wait")
}

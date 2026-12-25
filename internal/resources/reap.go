package resources

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

func (s Scope) Reap(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, "SELECT id,owner,generation,kind FROM resource_claims")
	if err != nil {
		return err
	}
	_, err = s.sweep(ctx, tx, rows, false)
	return err
}

func (s Scope) reapFor(ctx context.Context, tx *sql.Tx, c contract.Command) error {
	name := c.Fields["name"]
	queue, err := tx.QueryContext(ctx, "SELECT id,owner,generation,kind FROM resource_claims WHERE name=? AND kind='wait' ORDER BY seq", name)
	if err != nil {
		return err
	}
	head, err := s.sweep(ctx, tx, queue, true)
	if err != nil {
		return err
	}
	if c.Op == "resourceRun" && head != "" && c.Key != head {
		return nil
	}
	holders, err := tx.QueryContext(ctx, "SELECT id,owner,generation,kind FROM resource_claims WHERE name=? AND kind IN ('manual','run')", name)
	if err != nil {
		return err
	}
	_, err = s.sweep(ctx, tx, holders, false)
	return err
}

func (s Scope) sweep(ctx context.Context, tx *sql.Tx, rows *sql.Rows, prefix bool) (string, error) {
	expired, head, err := s.expired(ctx, tx, rows, prefix)
	if err != nil {
		return "", err
	}
	for _, id := range expired {
		s.cleanupLock(id)
		if _, err = tx.ExecContext(ctx, "DELETE FROM resource_claims WHERE id=?", id); err != nil {
			return "", err
		}
	}
	return head, nil
}

func (s Scope) expired(ctx context.Context, tx *sql.Tx, rows *sql.Rows, prefix bool) ([]string, string, error) {
	defer rows.Close()
	var expired []string
	for rows.Next() {
		var id, owner, kind string
		var generation int64
		if err := rows.Scan(&id, &owner, &generation, &kind); err != nil {
			return nil, "", err
		}
		if err := s.loadOwner(ctx, tx, owner, kind); err != nil {
			return nil, "", err
		}
		if !s.active(id, kind, s.Open[owner] == generation) {
			expired = append(expired, id)
		} else if prefix {
			return expired, id, nil
		}
	}
	return expired, "", rows.Err()
}

func (s Scope) active(id, kind string, connected bool) bool {
	if kind == "manual" {
		return connected
	}
	if kind == "wait" && !connected {
		return false
	}
	return s.locked(id)
}

func (s Scope) locked(id string) bool {
	if s.Profile == "" || !validJob.MatchString(id) {
		return false
	}
	path := filepath.Join(s.Profile, "job-"+id)
	file, err := os.OpenFile(path, os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return !errors.Is(err, os.ErrNotExist)
	}
	defer file.Close()
	return syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil
}

func (s Scope) cleanupLock(id string) {
	if s.Profile != "" && validJob.MatchString(id) && !s.locked(id) {
		_ = os.Remove(filepath.Join(s.Profile, "job-"+id))
	}
}

func (s Scope) loadOwner(ctx context.Context, tx *sql.Tx, owner, kind string) error {
	if _, ok := s.Open[owner]; ok || s.Lookup == nil || kind == "run" {
		return nil
	}
	gen, err := s.Lookup(ctx, tx, owner)
	if err == nil {
		s.Open[owner] = gen
	}
	return err
}

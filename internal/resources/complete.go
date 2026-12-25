package resources

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

func (s Scope) completion(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	job, outcome := c.Fields["job"], c.Fields["outcome"]
	if !validJob.MatchString(job) || c.Key != "done-"+job {
		return nil, contract.Fail("invalid_request")
	}
	switch outcome {
	case "success", "failure", "timeout", "cancelled":
	default:
		return nil, contract.Fail("invalid_request")
	}
	r, err := tx.ExecContext(ctx, "DELETE FROM resource_jobs WHERE job=? AND owner=?", job, c.Actor)
	if err != nil {
		return nil, err
	}
	n, err := r.RowsAffected()
	if n == 0 && !s.savedResult(c) {
		return nil, contract.Fail("forbidden")
	}
	return contract.Result{"notifyThread": c.Actor, "jobResult": job + ":" + outcome}, err
}

func (s Scope) savedResult(c contract.Command) bool {
	if s.Profile == "" {
		return false
	}
	job := c.Fields["job"]
	path := filepath.Join(s.Profile, "result-"+job+".json")
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer file.Close()
	var result struct{ Job, Owner, Outcome string }
	if json.NewDecoder(io.LimitReader(file, 1024)).Decode(&result) != nil {
		return false
	}
	return result.Job == job && result.Owner == c.Actor && result.Outcome == c.Fields["outcome"]
}

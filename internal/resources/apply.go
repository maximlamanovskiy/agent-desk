package resources

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Scope struct {
	Profile string
	Open    map[string]int64
	Idle    map[string]bool
	Lookup  func(context.Context, *sql.Tx, string) (int64, error)
}

var validName = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
var validJob = regexp.MustCompile(`^[A-Z2-7]{26}$`)

func (s Scope) Apply(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if c.Op == "resources" {
		return s.list(ctx, tx, c.Fields["cursor"])
	}
	if c.Op == "resourceDone" {
		return s.completion(ctx, tx, c)
	}
	if !validName.MatchString(c.Fields["name"]) {
		return nil, contract.Fail("invalid_request")
	}
	if err := s.reapFor(ctx, tx, c); err != nil {
		return nil, err
	}
	switch c.Op {
	case "createResource", "setResourceLimit", "deleteResource":
		return manage(ctx, tx, c)
	case "releaseResource":
		return release(ctx, tx, c)
	case "acquireResource", "resourceRun":
		return s.admit(ctx, tx, c)
	}
	return nil, contract.Fail("invalid_request")
}

func validText(v string) bool {
	return strings.TrimSpace(v) != "" && utf8.RuneCountInString(v) <= 256
}

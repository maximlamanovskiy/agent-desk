package composition

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/questions"
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"

	"strings"
	"sync"
	"time"
)

type candidate struct {
	hash     [32]byte
	expires  time.Time
	revision string
}
type inputs struct {
	sync.Mutex
	turns, links map[string]candidate
}

func (i *inputs) remember(c contract.Command) {
	prompt, turn := c.Fields["prompt"], c.Fields["turnId"]
	if prompt == "" || turn == "" || contract.Sensitive(prompt) || strings.HasPrefix(strings.TrimSpace(prompt), "AGENT_DESK_NOTICE") {
		return
	}
	i.Lock()
	defer i.Unlock()
	if i.turns == nil {
		i.turns = map[string]candidate{}
		i.links = map[string]candidate{}
	}
	expire(i.turns)
	expire(i.links)
	i.turns[c.Actor+"/"+turn] = candidate{hash: sha256.Sum256([]byte(prompt)), expires: time.Now().Add(5 * time.Minute)}
}
func expire(cache map[string]candidate) {
	for key, item := range cache {
		if time.Now().After(item.expires) || len(cache) > 1024 {
			delete(cache, key)
		}
	}
}
func (i *inputs) link(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	id := c.Fields["questionId"]
	if id == "" || c.Fields["text"] != "" {
		return nil, contract.Fail("confirmation_required")
	}
	owner, e := questions.Owner(ctx, tx, id)
	if e != nil {
		return nil, e
	}
	if owner != c.Actor || owner == "user" {
		return nil, contract.Fail("forbidden")
	}
	i.Lock()
	defer i.Unlock()
	v, ok := i.turns[owner+"/"+c.Fields["turnId"]]
	if ok && time.Now().Before(v.expires) {
		v.revision = c.Fields["expectedRevision"]
		i.links[id] = v
	}
	return contract.Result{"confirmationRequired": true, "questionId": id}, nil
}
func (i *inputs) mark(c contract.Command, r contract.Result) {
	if c.Actor != "user" || c.Op != "questions" {
		return
	}
	i.Lock()
	defer i.Unlock()
	rows, _ := r["questions"].([]map[string]any)
	for _, row := range rows {
		v := i.links[fmt.Sprint(row["questionId"])]
		row["chatCandidate"] = time.Now().Before(v.expires) && fmt.Sprint(row["revision"]) == v.revision
	}
}
func (i *inputs) confirmed(c contract.Command) bool {
	if c.Op != "answer" || c.Actor != "user" {
		return false
	}
	i.Lock()
	defer i.Unlock()
	v := i.links[c.Fields["questionId"]]
	return time.Now().Before(v.expires) && v.revision == c.Fields["expectedRevision"] && v.hash == sha256.Sum256([]byte(c.Fields["text"]))
}

package composition

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/questions"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"time"
)

type candidate struct {
	id       string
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
	if c.Fields["event"] != "UserPromptSubmit" || len(prompt) > 65536 || strings.TrimSpace(prompt) == "" || turn == "" || contract.Sensitive(prompt) || strings.HasPrefix(strings.TrimSpace(prompt), "AGENT_DESK_NOTICE") {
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
	i.turns[c.Actor+"/"+turn] = candidate{id: rand.Text(), hash: sha256.Sum256([]byte(prompt)), expires: time.Now().Add(5 * time.Minute)}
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
		if time.Now().Before(v.expires) && fmt.Sprint(row["revision"]) == v.revision {
			row["chatCandidate"] = v.id
			row["chatText"] = v.preview(row)
		}
	}
}
func (v candidate) preview(row map[string]any) string {
	options, _ := row["options"].([]string)
	draft, _ := row["draft"].(string)
	for _, text := range append([]string{draft}, options...) {
		if sha256.Sum256([]byte(text)) == v.hash && !contract.Sensitive(text) {
			return text
		}
	}
	return ""
}

func (i *inputs) confirmed(c contract.Command) bool {
	i.Lock()
	defer i.Unlock()
	v := i.links[c.Fields["questionId"]]
	return c.Actor == "user" && c.Op == "answer" && v.id == c.Fields["chatCandidate"] &&
		time.Now().Before(v.expires) && v.revision == c.Fields["expectedRevision"] &&
		v.hash == sha256.Sum256([]byte(c.Fields["text"]))
}

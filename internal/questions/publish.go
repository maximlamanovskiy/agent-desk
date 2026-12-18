package questions

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"

	"agent-desk/internal/contract"
)

func (op operation) publish(ctx context.Context) (contract.Result, error) {
	if op.Actor == "user" {
		return nil, contract.Fail("forbidden")
	}
	f := op.Fields
	if !slices.Contains([]string{"blocking", "decision", "later"}, f["impact"]) {
		return nil, contract.Fail("invalid_request")
	}
	for _, key := range []string{"topicKey", "questionKey", "text"} {
		if strings.TrimSpace(f[key]) == "" {
			return nil, contract.Fail("invalid_request")
		}
	}
	options, err := choices(f["options"], f["recommended"])
	if err != nil {
		return nil, err
	}
	topic, err := op.topic(ctx)
	if err != nil {
		return nil, err
	}
	return op.insertQuestion(ctx, topic, options)
}

func choices(raw, recommended string) (string, error) {
	values := []string{}
	if raw != "" {
		if !parseOptions(raw, &values) {
			return "", contract.Fail("invalid_request")
		}
	}
	for i, value := range values {
		if strings.TrimSpace(value) == "" || slices.Contains(values[:i], value) {
			return "", contract.Fail("invalid_request")
		}
	}
	if recommended != "" && !slices.Contains(values, recommended) {
		return "", contract.Fail("invalid_request")
	}
	b, err := json.Marshal(values)
	return string(b), err
}

func (op operation) topic(ctx context.Context) (string, error) {
	f := op.Fields
	title := f["title"]
	if title == "" {
		title = f["topicKey"]
	}
	var id string
	var matches bool
	err := op.tx.QueryRowContext(ctx, `SELECT id,title=? AND context=? FROM q_topics WHERE owner=? AND topic_key=?`, title, f["context"], op.Actor, f["topicKey"]).Scan(&id, &matches)
	if err == sql.ErrNoRows {
		id = rand.Text()
		_, err = op.tx.ExecContext(ctx, `INSERT INTO q_topics(id,owner,topic_key,title,context) VALUES(?,?,?,?,?)`, id, op.Actor, f["topicKey"], title, f["context"])
		return id, err
	}
	if err == nil && !matches {
		return "", contract.Fail("duplicate_key")
	}
	return id, err
}

func (op operation) insertQuestion(ctx context.Context, topic, options string) (contract.Result, error) {
	f := op.Fields
	var id string
	var revision int
	var matches bool
	err := op.tx.QueryRowContext(ctx, `SELECT id,revision,topic_id=? AND text=? AND impact=? AND options=? AND recommended=?
 FROM q_questions WHERE owner=? AND question_key=?`, topic, f["text"], f["impact"], options, f["recommended"], op.Actor, f["questionKey"]).Scan(&id, &revision, &matches)
	if err == sql.ErrNoRows {
		id = rand.Text()
		revision = 1
		_, err = op.tx.ExecContext(ctx, `INSERT INTO q_questions(id,topic_id,owner,question_key,text,impact,options,recommended) VALUES(?,?,?,?,?,?,?,?)`, id, topic, op.Actor, f["questionKey"], f["text"], f["impact"], options, f["recommended"])
		if err == nil {
			err = op.touch(ctx, topic)
		}
	} else if err == nil && !matches {
		return nil, contract.Fail("duplicate_key")
	}
	return contract.Result{"topicId": topic, "questionId": id, "revision": revision}, err
}

func parseOptions(raw string, values *[]string) bool {
	return json.Unmarshal([]byte(raw), values) == nil && len(*values) >= 2 && len(*values) <= 8
}

package questions

import (
	"context"
	"crypto/rand"
	"database/sql"
	"strings"

	"agent-desk/internal/contract"
)

type card struct {
	id, topic, owner, status, waiting, draft, lastID, lastText, channel string
	revision, draftRevision                                             int
	conflict                                                            bool
}

func (op operation) loadCard(ctx context.Context) (card, error) {
	q := card{id: op.Fields["questionId"]}
	err := op.tx.QueryRowContext(ctx, `SELECT q.topic_id,q.owner,q.status,q.waiting,q.revision,q.draft,q.draft_revision,q.conflict,
 coalesce(m.id,''),coalesce(m.text,''),coalesce(m.channel,'')
 FROM q_questions q LEFT JOIN q_messages m ON m.seq=(SELECT max(seq) FROM q_messages WHERE question_id=q.id AND author='user')
 WHERE q.id=?`, q.id).Scan(&q.topic, &q.owner, &q.status, &q.waiting, &q.revision, &q.draft, &q.draftRevision, &q.conflict, &q.lastID, &q.lastText, &q.channel)
	if err == sql.ErrNoRows {
		return q, contract.Fail("not_found")
	}
	return q, err
}

func (op operation) change(ctx context.Context) (contract.Result, error) {
	q, err := op.loadCard(ctx)
	if err != nil {
		return nil, err
	}
	if err = op.validate(q); err != nil {
		return nil, err
	}
	if err = op.touch(ctx, q.topic); err != nil {
		return nil, err
	}
	switch op.Op {
	case "draft":
		return op.saveDraft(ctx, q)
	case "dismissQuestion":
		return op.dismiss(ctx, q)
	case "resolve":
		return op.resolve(ctx, q)
	default:
		return op.message(ctx, q)
	}
}

func (op operation) validate(q card) error {
	panel := op.Op == "draft" || op.Op == "answer" || op.Op == "dismissQuestion"
	if panel != (op.Actor == "user") || (!panel && op.Actor != q.owner) {
		return contract.Fail("forbidden")
	}
	if err := checkRevision(op.Fields["expectedRevision"], q.revision); err != nil {
		return err
	}
	if panel {
		return checkRevision(op.Fields["draftRevision"], q.draftRevision)
	}
	return nil
}

func (op operation) saveDraft(ctx context.Context, q card) (contract.Result, error) {
	text, ok := op.Fields["text"]
	if !ok {
		return nil, contract.Fail("invalid_request")
	}
	_, err := op.tx.ExecContext(ctx, "UPDATE q_questions SET draft=?, draft_revision=draft_revision+1 WHERE id=?", text, q.id)
	return contract.Result{"questionId": q.id, "revision": q.revision, "draftRevision": q.draftRevision + 1}, err
}

func (op operation) resolve(ctx context.Context, q card) (contract.Result, error) {
	f := op.Fields
	if strings.TrimSpace(f["decision"]) == "" {
		return nil, contract.Fail("invalid_request")
	}
	if !q.canResolve(f["messageId"]) {
		return nil, contract.Fail("invalid_transition")
	}
	_, err := op.tx.ExecContext(ctx, `INSERT INTO q_decisions(question_id,version,previous,message_id,author,channel,decision,limitations)
 SELECT ?,coalesce(max(version),0)+1,max(version),?,?,?,?,? FROM q_decisions WHERE question_id=?`, q.id, q.lastID, op.Actor, q.channel, f["decision"], f["limitations"], q.id)
	if err != nil {
		return nil, err
	}
	if err = op.confirm(ctx, q.lastID); err != nil {
		return nil, err
	}
	_, err = op.tx.ExecContext(ctx, `UPDATE q_questions SET status='resolved',revision=revision+1 WHERE id=?`, q.id)
	return contract.Result{"questionId": q.id, "resolved": true, "revision": q.revision + 1}, err
}

func (op operation) message(ctx context.Context, q card) (contract.Result, error) {
	text := op.Fields["text"]
	if strings.TrimSpace(text) == "" {
		return nil, contract.Fail("invalid_request")
	}
	id := rand.Text()
	result := contract.Result{"questionId": q.id, "messageId": id, "revision": q.revision + 1}
	if op.Op == "clarify" {
		return result, op.clarify(ctx, q, id)
	}
	channel := "panel"
	if op.fromChat() {
		channel = "chat"
	}
	_, err := op.tx.ExecContext(ctx, `INSERT INTO q_messages(id,question_id,author,text,channel,delivery) VALUES(?,?,'user',?,?,'pending')`, id, q.id, text, channel)
	if err != nil {
		return nil, err
	}
	conflict := q.disputed(text, op.Fields["correction"] == "true")
	if op.Op == "answer" && text == q.draft {
		q.draft = ""
		q.draftRevision++
	}
	_, err = op.tx.ExecContext(ctx, `UPDATE q_questions SET revision=revision+1, status='open',waiting='agent', conflict=?,draft=?,draft_revision=? WHERE id=?`, conflict, q.draft, q.draftRevision, q.id)
	result["draftRevision"] = q.draftRevision
	result["conflict"] = conflict
	if q.owner != "" {
		result["notifyThread"] = q.owner
	}
	return result, err
}

func (op operation) fromChat() bool {
	return op.Op == "chatAnswer" || op.Fields["confirmedChat"] == "true"
}
func (q card) disputed(text string, correction bool) bool {
	if correction || q.waiting == "user" || q.waiting == "none" {
		return false
	}
	return q.conflict || (q.lastID != "" && q.lastText != text)
}

func (op operation) clarify(ctx context.Context, q card, id string) error {
	if q.status != "open" {
		return contract.Fail("invalid_transition")
	}
	if ref := op.Fields["messageId"]; ref != "" {
		if ref != q.lastID {
			return contract.Fail("invalid_transition")
		}
		if err := op.confirm(ctx, ref); err != nil {
			return err
		}
	}
	_, err := op.tx.ExecContext(ctx, `INSERT INTO q_messages(id,question_id,author,text,channel,delivery) VALUES(?,?,'agent',?,'agent','not_required')`, id, q.id, op.Fields["text"])
	if err != nil {
		return err
	}
	_, err = op.tx.ExecContext(ctx, `UPDATE q_questions SET revision=revision+1,waiting='user' WHERE id=?`, q.id)
	return err
}

func (q card) canResolve(id string) bool {
	return !q.conflict && q.status == "open" && q.waiting == "agent" && q.lastID != "" && id == q.lastID
}

func (op operation) dismiss(ctx context.Context, q card) (contract.Result, error) {
	if q.status != "open" {
		return nil, contract.Fail("invalid_transition")
	}
	_, err := op.tx.ExecContext(ctx, "UPDATE q_messages SET delivery='not_required' WHERE question_id=? AND delivery='pending'", q.id)
	if err != nil {
		return nil, err
	}
	_, err = op.tx.ExecContext(ctx, "UPDATE q_questions SET status='resolved', waiting='none', conflict=0, revision=revision+1 WHERE id=?", q.id)
	return contract.Result{"questionId": q.id, "revision": q.revision + 1, "resolved": true, "notifyThread": q.owner}, err
}

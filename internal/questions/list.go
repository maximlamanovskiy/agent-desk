package questions

import (
	"agent-desk/internal/contract"
	"context"
	"encoding/json"
	"slices"
	"strconv"
)

func (op operation) list(ctx context.Context) (contract.Result, error) {
	f := op.Fields
	cursor, err := offset(f["cursor"])
	if err != nil {
		return nil, err
	}
	if !slices.Contains([]string{"", "open", "resolved"}, f["status"]) || !slices.Contains([]string{"", "true", "false"}, f["archived"]) {
		return nil, contract.Fail("invalid_request")
	}
	rows, err := op.query(ctx, `SELECT q.id questionId,q.topic_id topicId,t.title,t.context,q.owner,q.text,q.impact,q.options,q.recommended,
 q.status,q.waiting,t.archived,q.revision,t.revision topicRevision,q.conflict,q.draft,q.draft_revision draftRevision
 FROM q_questions q JOIN q_topics t ON q.topic_id=t.id WHERE (?1='user' OR q.owner=?1)
 AND (?2='' OR q.owner=?2) AND (?3='' OR q.topic_id=?3) AND (?4='' OR q.status=?4)
 AND (?5='' OR t.archived=(?5='true')) AND (?6='' OR q.id=?6)
 ORDER BY CASE q.impact WHEN 'blocking' THEN 0 WHEN 'decision' THEN 1 ELSE 2 END,q.rowid ASC LIMIT 51 OFFSET ?7`,
		op.Actor, f["sessionId"], f["topicId"], f["status"], f["archived"], f["questionId"], cursor)
	if err != nil {
		return nil, err
	}
	result := contract.Result{}
	if len(rows) > 50 {
		result["cursor"] = strconv.Itoa(cursor + 50)
		rows = rows[:50]
	}
	for _, row := range rows {
		if err = op.details(ctx, row); err != nil {
			return nil, err
		}
	}
	result["questions"] = rows
	return result, nil
}

func offset(value string) (int, error) {
	if value == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 {
		return 0, contract.Fail("invalid_request")
	}
	return n, nil
}

func (op operation) details(ctx context.Context, row map[string]any) error {
	if op.Actor != "user" {
		delete(row, "draft")
		delete(row, "draftRevision")
	}
	var choices []string
	if err := json.Unmarshal([]byte(row["options"].(string)), &choices); err != nil {
		return err
	}
	row["options"] = choices
	messages, err := op.query(ctx, `SELECT id messageId,author,text,channel,delivery,created FROM q_messages WHERE question_id=? ORDER BY seq`, row["questionId"])
	if err != nil {
		return err
	}
	row["messages"] = messages
	decisions, err := op.query(ctx, `SELECT message_id messageId,decision,limitations,version,previous,channel,author FROM q_decisions WHERE question_id=? ORDER BY version`, row["questionId"])
	row["decisions"] = decisions
	return err
}

func (op operation) query(ctx context.Context, sql string, args ...any) ([]map[string]any, error) {
	rows, err := op.tx.QueryContext(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	values := make([]any, len(columns))
	dest := make([]any, len(columns))
	for i := range columns {
		dest[i] = &values[i]
	}
	records := []map[string]any{}
	for rows.Next() {
		if err = rows.Scan(dest...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(columns))
		for i, k := range columns {
			row[k] = field(k, values[i])
		}
		records = append(records, row)
	}
	return records, rows.Err()
}

func field(name string, v any) any {
	n, ok := v.(int64)
	if !ok {
		return v
	}
	if name == "conflict" || name == "archived" {
		return n != 0
	}
	return int(n)
}

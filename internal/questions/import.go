package questions

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
)

type transfer struct {
	query, table, columns string
}

func Import(ctx context.Context, tx *sql.Tx, old *sql.DB) error {
	source, err := old.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = source.Rollback() }()
	var archived bool
	err = source.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='topic_archives')").Scan(&archived)
	if err != nil {
		return err
	}
	if err = checkReferences(ctx, source, archived); err != nil {
		return err
	}
	for _, step := range transfers(archived) {
		if err = step.copy(ctx, source, tx); err != nil {
			return err
		}
	}
	return source.Commit()
}

func checkReferences(ctx context.Context, source *sql.Tx, archived bool) error {
	query := `SELECT EXISTS(
 SELECT 1 FROM questions q LEFT JOIN topics t ON q.topic_id=t.id WHERE t.id IS NULL
 UNION ALL SELECT 1 FROM drafts d LEFT JOIN questions q ON d.question_id=q.id WHERE q.id IS NULL
 UNION ALL SELECT 1 FROM messages m LEFT JOIN questions q ON m.question_id=q.id WHERE q.id IS NULL
 UNION ALL SELECT 1 FROM decisions d LEFT JOIN messages m ON m.id=d.message_id AND m.question_id=d.question_id AND m.author='user' WHERE m.id IS NULL`
	if archived {
		query += ` UNION ALL SELECT 1 FROM topic_archives a LEFT JOIN topics t ON a.topic_id=t.id WHERE t.id IS NULL`
	}
	var orphan bool
	if err := source.QueryRowContext(ctx, query+")").Scan(&orphan); err != nil {
		return err
	}
	if orphan {
		return errors.New("unmatched legacy question reference")
	}
	return nil
}

func transfers(archived bool) []transfer {
	flag := "0"
	if archived {
		flag = "EXISTS(SELECT 1 FROM topic_archives a WHERE a.topic_id=t.id)"
	}
	return []transfer{
		{`SELECT t.id,coalesce((SELECT CASE WHEN count(DISTINCT author)=1 THEN min(author) END FROM questions WHERE topic_id=t.id),''),t.title,t.context,` + flag + ` FROM topics t ORDER BY t.rowid`,
			"q_topics", "id,owner,title,context,archived"},
		{`SELECT q.id,q.topic_id,q.author,q.author,q.context,
 CASE WHEN json_valid(q.context) THEN coalesce(q.context->>'text',q.context) ELSE q.context END,
 'decision',CASE WHEN json_valid(q.context) THEN coalesce(q.context->'options','[]') ELSE '[]' END,
 CASE WHEN json_valid(q.context) THEN coalesce(q.context->>'recommendedOption','') ELSE '' END,
 q.status,q.waiting,coalesce(d.text,''),coalesce(d.rowid,0)
 FROM questions q LEFT JOIN drafts d ON d.question_id=q.id ORDER BY q.rowid`,
			"q_questions", "id,topic_id,owner,original_author,original_context,text,impact,options,recommended,status,waiting,draft,draft_revision"},
		{`SELECT seq,id,question_id,author,text,'legacy',delivery,created FROM messages ORDER BY seq`,
			"q_messages", "seq,id,question_id,author,text,channel,delivery,created"},
		{`SELECT d.question_id,1,d.message_id,q.author,'legacy',d.decision,d.limitations FROM decisions d JOIN questions q ON q.id=d.question_id`,
			"q_decisions", "question_id,version,message_id,author,channel,decision,limitations"},
	}
}

var oldAuthor = regexp.MustCompile(`^Codex · ([0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12})$`)

func (s transfer) copy(ctx context.Context, source, tx *sql.Tx) error {
	rows, err := source.QueryContext(ctx, s.query)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	columns := strings.Split(s.columns, ",")
	values := make([]any, len(columns))
	dest := make([]any, len(columns))
	for i := range columns {
		dest[i] = &values[i]
	}
	placeholders := "(" + strings.Repeat("?,", len(columns)-1) + "?)"
	insert := "INSERT INTO " + s.table + "(" + s.columns + ") VALUES " + placeholders + " ON CONFLICT DO NOTHING"
	compare := "SELECT EXISTS(SELECT 1 FROM " + s.table + " WHERE (" + s.columns + ")=" + placeholders + ")"
	for rows.Next() {
		if err = readRecord(rows, dest, values); err != nil {
			return err
		}
		normalize(columns, values)
		if _, err = tx.ExecContext(ctx, insert, values...); err != nil {
			return err
		}
		var same bool
		if err = tx.QueryRowContext(ctx, compare, values...).Scan(&same); err != nil {
			return err
		}
		if !same {
			return errors.New("conflicting legacy record in " + s.table)
		}
	}
	return rows.Err()
}

func normalize(columns []string, values []any) {
	for i, key := range columns {
		if key != "owner" {
			continue
		}
		raw, _ := values[i].(string)
		values[i] = ""
		if match := oldAuthor.FindStringSubmatch(raw); match != nil {
			values[i] = match[1]
		}
	}
}

func readRecord(rows *sql.Rows, dest, values []any) error {
	if err := rows.Scan(dest...); err != nil {
		return err
	}
	if contract.ContainsSensitive(values) {
		return errors.New("protected legacy record")
	}
	return nil
}

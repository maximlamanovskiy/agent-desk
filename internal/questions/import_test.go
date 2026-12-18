package questions

import (
	"database/sql"
	"testing"
)

const legacy = `
 CREATE TABLE topics(id,title,context);
 CREATE TABLE questions(id,topic_id,author,context,status,waiting);
 CREATE TABLE messages(seq INTEGER PRIMARY KEY,id,question_id,author,text,delivery,created);
 CREATE TABLE drafts(question_id,text);
 CREATE TABLE decisions(question_id,message_id,decision,limitations);
 CREATE TABLE topic_archives(topic_id);
 INSERT INTO topics VALUES ('t','release','scope');
 INSERT INTO questions VALUES('q','t','Codex · 12345678-1234-1234-1234-123456789abc','{"text":"when?","options":["A","B"]}','resolved','agent');
 INSERT INTO messages VALUES (8,'m','q','user','A','confirmed','2026-01-02'),(2,'a','q','agent','why','not_required','2026-01-01');
 INSERT INTO drafts(rowid,question_id,text) VALUES (123,'q','private');
 INSERT INTO decisions VALUES ('q','m','A','limited');
 INSERT INTO topic_archives VALUES ('t');`

func TestImportLegacyHistory(t *testing.T) {
	t.Parallel()
	old := open(t, legacy)
	d := desk{t, open(t, Schema)}
	d.loadTwice(old)
	row := d.first("user")
	if row["owner"] != "12345678-1234-1234-1234-123456789abc" || row["draftRevision"] != 123 || row["archived"] != true || row["text"] != "when?" {
		t.Fatal("import lost owner, draft, archive or question")
	}
	checkHistory(t, row)
}

func checkHistory(t *testing.T, row map[string]any) {
	t.Helper()
	m := row["messages"].([]map[string]any)
	if len(m) != 2 || m[1]["messageId"] != "m" || m[1]["delivery"] != "confirmed" {
		t.Fatal("incorrect order or delivery")
	}
	if row["decisions"].([]map[string]any)[0]["limitations"] != "limited" {
		t.Fatal("lost limitations")
	}
}

func (d desk) loadTwice(old *sql.DB) {
	d.Helper()
	for range 2 {
		tx, err := d.db.BeginTx(d.Context(), nil)
		if err != nil {
			d.Fatal(err)
		}
		if err = Import(d.Context(), tx, old); err != nil {
			_ = tx.Rollback()
			d.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			d.Fatal(err)
		}
	}
}

func TestImportConflict(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, mutation, want string }{
		{"orphan", "UPDATE messages SET question_id='other'", "unmatched legacy question reference"},
		{"changed owner", "UPDATE questions SET author='other'", "conflicting legacy record in q_topics"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			old := open(t, legacy)
			d := desk{t, open(t, Schema)}
			d.loadTwice(old)
			if _, err := old.ExecContext(t.Context(), tc.mutation); err != nil {
				t.Fatal(err)
			}
			tx, err := d.db.BeginTx(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			err = Import(t.Context(), tx, old)
			if err == nil || err.Error() != tc.want {
				t.Fatal(err)
			}
		})
	}
}

func TestRejectProtectedInput(t *testing.T) {
	t.Parallel()
	old := open(t, legacy+`UPDATE messages SET text='{"password":"example"}'`)
	db := open(t, Schema)
	tx, e := db.BeginTx(t.Context(), nil)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if e = Import(t.Context(), tx, old); e == nil || e.Error() != "protected legacy record" {
		t.Fatalf("import safety: %v", e)
	}
}

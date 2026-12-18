package composition

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/storage"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

const oldQuestions = `
CREATE TABLE topics(id,title,context);
CREATE TABLE questions(id,topic_id,author,context,status,waiting);
CREATE TABLE messages(seq INTEGER PRIMARY KEY,id,question_id,author,text,delivery,created);
CREATE TABLE drafts(question_id,text);
CREATE TABLE decisions(question_id,message_id,decision,limitations);
CREATE TABLE topic_archives(topic_id);
INSERT INTO topics VALUES ('topic','Сборка','Стенд');
INSERT INTO questions VALUES('q','topic','Codex · 12345678-1234-1234-1234-123456789abc','Образ?','open','agent');
INSERT INTO messages VALUES(1,'reply','q','user','original','pending','2026-01-02');
INSERT INTO drafts(rowid,question_id,text) VALUES (123,'q','local');`
const oldAssignments = `
CREATE TABLE assignments(id,dispatcher,executor,executor_name,title,task,criterion);
CREATE TABLE reports(assignment_id,revision,actor,event_key,status,note,due,question_id,created,request);
INSERT INTO assignments VALUES('a','d','12345678-1234-1234-1234-123456789abc','CI','Сборка','Check','OK');
INSERT INTO reports VALUES('a',1,'d','1','prepared','start',null,null,'2026-01-01T11:00:00+00:00','{}'),
 ('a',2,'12345678-1234-1234-1234-123456789abc','2','question','image',null,'q','2026-01-01T12:00:00+00:00','{}');`

func fixture(t *testing.T, dir, name, query string) {
	t.Helper()
	db, e := sql.Open("sqlite3", filepath.Join(dir, name+".sqlite3"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.ExecContext(t.Context(), query); e != nil {
		t.Fatal(e)
	}
}
func TestCutover(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	fixture(t, dir, "questions", oldQuestions)
	fixture(t, dir, "assignments", oldAssignments)
	d := databaseFor(t)
	before := sourceHashes(t, dir)
	result, e := Import(t.Context(), d.DB, dir)
	if e != nil || result["reports"] != 2 || result["unknownQuestionOwners"] != 0 {
		t.Fatalf("import %v: %v", result, e)
	}
	for _, entry := range []struct{ op, field string }{{"deliveries", "messages"}, {"assignments", "assignments"}, {"questions", "questions"}} {
		r, e := d.Call(t.Context(), contract.Command{Op: entry.op, Actor: "user"})
		if e != nil || len(r[entry.field].([]map[string]any)) != 1 {
			t.Fatalf("%s: %v", entry.op, e)
		}
	}
	if before != sourceHashes(t, dir) {
		t.Fatal("import modified a source database")
	}
}
func TestBadImport(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	fixture(t, dir, "questions", oldQuestions)
	fixture(t, dir, "assignments", oldAssignments+"UPDATE reports SET question_id='missing' WHERE revision=2")
	d := databaseFor(t)
	if _, e := Import(t.Context(), d.DB, dir); e == nil {
		t.Fatal("dangling question")
	}
	var n int
	if e := d.DB.QueryRowContext(t.Context(), "SELECT count(*) FROM q_questions").Scan(&n); e != nil || n != 0 {
		t.Fatalf("rollback: %d %v", n, e)
	}
}

func TestCleanupPreservesPendingDraft(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	fixture(t, dir, "questions", oldQuestions)
	fixture(t, dir, "assignments", oldAssignments)
	d := databaseFor(t)
	ctx := t.Context()
	if _, e := Import(ctx, d.DB, dir); e != nil {
		t.Fatal(e)
	}
	addOld(t, d)
	if _, e := d.Call(ctx, contract.Command{Op: "retention", Actor: "user", Key: "enable", Fields: map[string]string{"days": "7"}}); e != nil {
		t.Fatal(e)
	}
	if e := storage.Maintain(ctx, d.DB); e != nil {
		t.Fatal(e)
	}
	remaining(t, d)
	if _, e := d.DB.ExecContext(ctx, "VACUUM"); e != nil {
		t.Fatal(e)
	}
	r, e := d.Call(ctx, contract.Command{Op: "questions", Actor: "user"})
	if e != nil {
		t.Fatal(e)
	}
	checkDraft(t, r)
}
func checkDraft(t *testing.T, r contract.Result) {
	t.Helper()
	q := r["questions"].([]map[string]any)[0]
	if q["draft"] != "local" || q["draftRevision"] != 123 || q["messages"].([]map[string]any)[0]["delivery"] != "pending" {
		t.Fatal("cleanup changed active data")
	}
}

func sourceHashes(t *testing.T, dir string) [2][32]byte {
	t.Helper()
	var hashes [2][32]byte
	for i, name := range []string{"questions", "assignments"} {
		b, err := os.ReadFile(filepath.Join(dir, name+".sqlite3"))
		if err != nil {
			t.Fatal(err)
		}
		hashes[i] = sha256.Sum256(b)
	}
	return hashes
}

func TestFinalImportPreservesLatestDraft(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	fixture(t, dir, "questions", oldQuestions)
	fixture(t, dir, "assignments", oldAssignments)
	trial := databaseFor(t)
	if _, err := Import(t.Context(), trial.DB, dir); err != nil {
		t.Fatal(err)
	}
	fixture(t, dir, "questions", "UPDATE drafts SET text='last change'")
	before := sourceHashes(t, dir)
	final := databaseFor(t)
	if _, err := Import(t.Context(), final.DB, dir); err != nil {
		t.Fatal(err)
	}
	assertDraft(t, final, "last change")
	if _, err := final.DB.ExecContext(t.Context(), "UPDATE q_questions SET draft='new data' WHERE id='q'"); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(t.Context(), final.DB, dir); fmt.Sprint(err) != "profile_not_empty" {
		t.Fatal(err)
	}
	assertDraft(t, final, "new data")
	if before != sourceHashes(t, dir) {
		t.Fatal("source changed during cutover")
	}
}

func assertDraft(t *testing.T, d *Desk, want string) {
	t.Helper()
	var got string
	if err := d.DB.QueryRowContext(t.Context(), "SELECT draft FROM q_questions WHERE id='q'").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("draft %q, want %q", got, want)
	}
}

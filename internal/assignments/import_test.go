package assignments

import "testing"

func TestImportLegacyHistoryTwice(t *testing.T) {
	t.Parallel()
	old := database(t, `
 CREATE TABLE assignments(id,dispatcher,executor,executor_name,title,task,criterion);
 CREATE TABLE reports(assignment_id,revision,actor,event_key,status,note,due,question_id,created,request);
 INSERT INTO assignments VALUES('a','d','w','Name','Title','Task','Criterion');
 INSERT INTO reports VALUES('a',1,'d','1','prepared','start','2026-01-01T12:00:00+00:00',null,'2026-01-01T11:00:00+00:00','{}'),
 ('a',2,'w','2','working','progress',null,null,'2026-01-01T12:00:00+00:00','{}'),
 ('a',3,'w','3','blocked','reason',null,null,'2026-01-01T13:00:00+00:00','{}');`)
	tx := journal(t)
	for range 2 {
		if err := Import(t.Context(), tx, old); err != nil {
			t.Fatal(err)
		}
	}
	item := onlyAssignment(t, tx, "user")
	if item["reason"] != "blocked" || item["stage"] != "working" {
		t.Fatal(item)
	}
	history := item["history"].([]map[string]any)
	if len(history) != 3 || history[0]["due"] != "2026-01-01T12:00:00+00:00" || history[2]["revision"] != 3 {
		t.Fatal(history)
	}
}

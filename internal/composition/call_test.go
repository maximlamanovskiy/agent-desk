package composition

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/storage"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func databaseFor(t *testing.T) *Desk {
	t.Helper()
	db, e := Open(t.Context(), t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &Desk{DB: db}
}
func TestDelivery(t *testing.T) {
	t.Parallel()
	d := databaseFor(t)
	call := func(c contract.Command) contract.Result {
		t.Helper()
		r, e := d.Call(t.Context(), c)
		if e != nil {
			t.Fatalf("%s: %v", c.Op, e)
		}
		return r
	}
	pub := contract.Command{Actor: "a", Op: "publish", Key: "1", Fields: map[string]string{"topicKey": "t", "questionKey": "q", "impact": "decision", "text": "Pick one"}}
	id := call(pub)["questionId"].(string)
	answer := contract.Command{Actor: "user", Op: "answer", Key: "2", Fields: map[string]string{"questionId": id, "text": "ok", "expectedRevision": "1", "draftRevision": "0"}}
	reply := call(answer)
	if call(answer)["messageId"] != reply["messageId"] {
		t.Fatal("duplicate response")
	}
	answer.Fields["text"] = "other"
	expectError(t, d, answer, "duplicate_key")
	messages := call(contract.Command{Op: "pending", Actor: "a"})["messages"].([]map[string]any)
	if len(messages) != 1 {
		t.Fatal("notification count", len(messages))
	}
	ack := contract.Command{Op: "acknowledge", Actor: "b", Key: "3", Fields: map[string]string{"messageId": messages[0]["messageId"].(string)}}
	expectError(t, d, ack, "not_found")
	ack.Actor = "a"
	call(ack)
	call(contract.Command{Op: "resolve", Actor: "a", Key: "4", Fields: map[string]string{"questionId": id, "messageId": reply["messageId"].(string), "decision": "yes", "expectedRevision": "2"}})
	history := call(contract.Command{Op: "questions", Actor: "user", Fields: map[string]string{"status": "resolved"}})
	raw, e := json.Marshal(history)
	if e != nil || !strings.Contains(string(raw), "yes") {
		t.Fatalf("history: %v", e)
	}
}
func expectError(t *testing.T, d *Desk, c contract.Command, code string) {
	t.Helper()
	_, e := d.Call(t.Context(), c)
	if e == nil || e.Error() != code {
		t.Fatalf("%s: %v", c.Op, e)
	}
}
func TestUnverifiedChat(t *testing.T) {
	t.Parallel()
	expectError(t, databaseFor(t), contract.Command{Actor: "thread", Op: "chatAnswer", Key: "1", Fields: map[string]string{"text": "approve"}}, "confirmation_required")
}
func TestCleanup(t *testing.T) {
	t.Parallel()
	d := databaseFor(t)
	ctx := t.Context()
	addOld(t, d)
	preview := contract.Command{Actor: "user", Op: "previewCleanup", Fields: map[string]string{"days": "7"}}
	r, e := d.Call(ctx, preview)
	if e != nil || r["count"] != int64(1) {
		t.Fatalf("preview %v %v", r, e)
	}
	addOld(t, d)
	cleanup := contract.Command{Actor: "user", Op: "cleanup", Key: "clean", Fields: map[string]string{"previewId": fmt.Sprint(r["previewId"])}}
	expectError(t, d, cleanup, "stale_revision")
	if e = storage.Maintain(ctx, d.DB); e != nil {
		t.Fatal(e)
	}
	r, e = d.Call(ctx, preview)
	if e != nil || r["count"] != int64(2) {
		t.Fatalf("disabled: %v %v", r, e)
	}
	cleanup.Fields["previewId"] = fmt.Sprint(r["previewId"])
	r, e = d.Call(ctx, cleanup)
	if e != nil || r["count"] != int64(2) {
		t.Fatalf("clean: %v %v", r, e)
	}
	remaining(t, d)
}
func remaining(t *testing.T, d *Desk) {
	t.Helper()
	var old, fresh int
	e := d.DB.QueryRowContext(t.Context(), "SELECT count(*) FILTER(WHERE created=1), count(*) FILTER(WHERE created>1) FROM telemetry").Scan(&old, &fresh)
	if e != nil || old != 0 || fresh == 0 {
		t.Fatalf("remaining %d %d %v", old, fresh, e)
	}
}
func addOld(t *testing.T, d *Desk) {
	t.Helper()
	if _, e := d.DB.ExecContext(context.Background(), "INSERT INTO telemetry(kind,created) VALUES('observe',1)"); e != nil {
		t.Fatal(e)
	}
}

func TestDismissQuestion(t *testing.T) {
	t.Parallel()
	d := databaseFor(t)
	call := func(c contract.Command) contract.Result {
		t.Helper()
		r, err := d.Call(t.Context(), c)
		if err != nil {
			t.Fatalf("%s: %v", c.Op, err)
		}
		return r
	}
	publish := func(key string) string {
		return call(contract.Command{Actor: "owner", Op: "publish", Key: key, Fields: map[string]string{"topicKey": "release", "title": "Release", "questionKey": key, "text": key, "impact": "decision"}})["questionId"].(string)
	}
	id := publish("when")
	other := publish("where")
	call(contract.Command{Actor: "user", Op: "answer", Key: "answer", Fields: map[string]string{"questionId": id, "text": "Monday", "expectedRevision": "1", "draftRevision": "0"}})
	closeQuestion := contract.Command{Actor: "user", Op: "dismissQuestion", Key: "close", Fields: map[string]string{"questionId": id, "expectedRevision": "2", "draftRevision": "0"}}
	call(closeQuestion)
	call(closeQuestion)
	list := func(status string) []map[string]any {
		return call(contract.Command{Actor: "user", Op: "questions", Fields: map[string]string{"status": status, "archived": "false"}})["questions"].([]map[string]any)
	}
	if open := list("open"); len(open) != 1 || open[0]["questionId"] != other {
		t.Fatal("wrong open questions", open)
	}
	checkDismissedHistory(t, list("resolved"), id)
	if len(call(contract.Command{Actor: "owner", Op: "check_answers"})["answers"].([]map[string]any)) != 0 {
		t.Fatal("obsolete answer still pending")
	}
	notices := call(contract.Command{Actor: "owner", Op: "pending"})["messages"].([]map[string]any)
	if len(notices) != 2 || notices[1]["subject"] != "dismissQuestion" || notices[1]["objectId"] != id {
		t.Fatal("wrong closure notice", notices)
	}
}

func checkDismissedHistory(t *testing.T, history []map[string]any, id string) {
	t.Helper()
	if len(history) != 1 || history[0]["questionId"] != id || len(history[0]["decisions"].([]map[string]any)) != 0 {
		t.Fatal("wrong history", history)
	}
	messages := history[0]["messages"].([]map[string]any)
	if len(messages) != 1 || messages[0]["text"] != "Monday" {
		t.Fatal("answer changed", messages)
	}
}

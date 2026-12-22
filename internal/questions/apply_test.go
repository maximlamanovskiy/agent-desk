package questions

import (
	"agent-desk/internal/contract"
	"testing"
)

func TestDraftIsolation(t *testing.T) {
	t.Parallel()
	d := desk{t, open(t, Schema)}
	id := d.publish()
	f := fields{"questionId": id, "text": "today", "expectedRevision": "1", "draftRevision": "0"}
	d.run("user", "draft", f)
	f["text"] = "tomorrow"
	d.reject(contract.Command{Actor: "user", Op: "draft", Fields: f}, "stale_revision")
	if d.first("user")["draft"] != "today" {
		t.Fatal("draft lost")
	}
	if _, found := d.first("owner")["draft"]; found {
		t.Fatal("private draft exposed")
	}
}

func TestSendEditedAnswer(t *testing.T) {
	t.Parallel()
	d := desk{t, open(t, Schema)}
	id := d.publish()
	f := fields{"questionId": id, "text": "today", "expectedRevision": "1", "draftRevision": "0"}
	d.run("user", "draft", f)
	f["text"] = "tomorrow"
	d.reject(contract.Command{Actor: "user", Op: "answer", Fields: f}, "stale_revision")
	f["draftRevision"] = "1"
	d.run("user", "answer", f)
	row := d.first("user")
	if row["draft"] != "today" || row["messages"].([]map[string]any)[0]["text"] != "tomorrow" {
		t.Fatal("edited answer or draft lost")
	}
}

func TestDecisionHistory(t *testing.T) {
	t.Parallel()
	d := desk{t, open(t, Schema)}
	id := d.publish()
	a := d.run("user", "answer", fields{"questionId": id, "text": "today", "expectedRevision": "1", "draftRevision": "0"})
	d.run("owner", "resolve", fields{"questionId": id, "messageId": a["messageId"].(string), "decision": "today", "expectedRevision": "2"})
	q := d.first("user")
	d.run("user", "archive", fields{"topicId": q["topicId"].(string), "expectedRevision": "3"})
	b := d.run("owner", "chatAnswer", fields{"questionId": id, "text": "tomorrow", "expectedRevision": "3"})
	d.reject(contract.Command{Actor: "owner", Op: "resolve", Fields: fields{"questionId": id, "messageId": b["messageId"].(string), "decision": "tomorrow", "expectedRevision": "4"}}, "invalid_transition")
	d.run("owner", "clarify", fields{"questionId": id, "messageId": b["messageId"].(string), "text": "change date?", "expectedRevision": "4"})
	c := d.run("user", "answer", fields{"questionId": id, "text": "yes", "expectedRevision": "5", "draftRevision": "0"})
	d.run("owner", "resolve", fields{"questionId": id, "messageId": c["messageId"].(string), "decision": "tomorrow", "expectedRevision": "6"})
	q = d.first("user")
	versions := q["decisions"].([]map[string]any)
	if q["archived"] != false || len(versions) != 2 || versions[1]["previous"] != 1 || versions[0]["decision"] != "today" || versions[1]["decision"] != "tomorrow" {
		t.Fatal("decision history mismatch")
	}
	if q["messages"].([]map[string]any)[1]["channel"] != "chat" {
		t.Fatal("chat source lost")
	}
}

func TestOwnerAcknowledgement(t *testing.T) {
	t.Parallel()
	d := desk{t, open(t, Schema)}
	id := d.publish()
	d.run("user", "answer", fields{"questionId": id, "text": "today", "expectedRevision": "1", "draftRevision": "0"})
	pending := d.run("owner", "check_answers", nil)["answers"].([]map[string]any)
	f := fields{"messageId": pending[0]["messageId"].(string)}
	d.reject(contract.Command{Actor: "other", Op: "acknowledge_answer", Fields: f}, "forbidden")
	d.run("owner", "acknowledge_answer", f)
	if len(d.run("owner", "check_answers", nil)["answers"].([]map[string]any)) != 0 {
		t.Fatal("answer still pending")
	}
}

func TestExplicitCorrection(t *testing.T) {
	t.Parallel()
	d := desk{t, open(t, Schema)}
	id := d.publish()
	d.run("owner", "chatAnswer", fields{"questionId": id, "text": "today", "expectedRevision": "1"})
	r := d.run("user", "answer", fields{"questionId": id, "text": "tomorrow", "expectedRevision": "2", "draftRevision": "0", "correction": "true"})
	d.run("owner", "resolve", fields{"questionId": id, "messageId": r["messageId"].(string), "decision": "tomorrow", "expectedRevision": "3"})
	q := d.first("user")
	if q["status"] != "resolved" || len(q["messages"].([]map[string]any)) != 2 {
		t.Fatal("correction lost")
	}
}

func TestDismissQuestionGuards(t *testing.T) {
	t.Parallel()
	d := desk{t, open(t, Schema)}
	f := fields{"questionId": d.publish(), "expectedRevision": "1", "draftRevision": "0"}
	d.reject(contract.Command{Actor: "owner", Op: "dismissQuestion", Fields: f}, "forbidden")
	d.run("user", "draft", fields{"questionId": f["questionId"], "expectedRevision": "1", "draftRevision": "0", "text": "private"})
	d.reject(contract.Command{Actor: "user", Op: "dismissQuestion", Fields: f}, "stale_revision")
	f["draftRevision"] = "1"
	d.run("user", "dismissQuestion", f)
	if d.first("user")["draft"] != "private" {
		t.Fatal("draft lost")
	}
	f["expectedRevision"] = "2"
	d.reject(contract.Command{Actor: "user", Op: "dismissQuestion", Fields: f}, "invalid_transition")
}

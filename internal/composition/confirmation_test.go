package composition

import (
	"agent-desk/internal/contract"
	"testing"
	"time"
)

func TestChatConfirmation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, prompt, preview, channel string }{
		{"option", "original", "original", "chat"},
		{"paste", "free text", "", "chat"},
		{"ordinary send", "original", "original", "panel"},
	} {
		t.Run(tc.name, func(t *testing.T) {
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
			pub := call(contract.Command{Actor: "a", Op: "publish", Key: "1", Fields: map[string]string{"topicKey": "t", "questionKey": "q", "impact": "decision", "text": "Pick one", "options": `["original","other"]`}})
			id := pub["questionId"].(string)
			call(contract.Command{Actor: "a", Op: "observe", Key: "2", Fields: map[string]string{"connectionId": "test", "event": "UserPromptSubmit", "turnId": "test", "prompt": tc.prompt}})
			call(contract.Command{Actor: "a", Op: "chatAnswer", Key: "3", Fields: map[string]string{"questionId": id, "turnId": "test", "expectedRevision": "1"}})
			read := contract.Command{Actor: "a", Op: "check_answers"}
			if len(call(read)["answers"].([]map[string]any)) != 0 {
				t.Fatal("unconfirmed input recorded")
			}
			row := call(contract.Command{Actor: "user", Op: "questions"})["questions"].([]map[string]any)[0]
			if row["chatText"] != tc.preview || row["chatCandidate"] == nil {
				t.Fatal("unexpected chat preview")
			}
			fields := map[string]string{"questionId": id, "text": tc.prompt, "expectedRevision": "1", "draftRevision": "0"}
			answer := contract.Command{Actor: "user", Op: "answer", Key: "4", Fields: fields}
			if tc.channel == "chat" {
				fields["chatCandidate"] = row["chatCandidate"].(string)
				fields["text"] = "other"
				expectError(t, d, answer, "confirmation_required")
				fields["text"] = tc.prompt
				fields["draftRevision"] = "1"
				expectError(t, d, answer, "stale_revision")
				fields["draftRevision"] = "0"
			}
			sent := call(answer)
			assertChatDelivery(t, call, chatDelivery{answer, read, sent, tc.channel})
		})
	}
}
func TestFilter(t *testing.T) {
	t.Parallel()
	d := databaseFor(t)
	for _, s := range []string{"otp=example", "glpat-fictional-example", "[\"otp=example\"]"} {
		expectError(t, d, contract.Command{Actor: "a", Op: "publish", Key: "key", Fields: map[string]string{"topicKey": "t", "questionKey": "q", "impact": "later", "text": s}}, "invalid_request")
	}
}

type chatDelivery struct {
	answer, read contract.Command
	sent         contract.Result
	channel      string
}

func assertChatDelivery(t *testing.T, call func(contract.Command) contract.Result, want chatDelivery) {
	t.Helper()
	if call(want.answer)["messageId"] != want.sent["messageId"] {
		t.Fatal("confirmation replay")
	}
	messages := call(want.read)["answers"].([]map[string]any)
	if len(messages) != 1 || messages[0]["channel"] != want.channel {
		t.Fatal("wrong delivery count or source")
	}
}

func TestExcludedChatPrompts(t *testing.T) {
	t.Parallel()
	for _, prompt := range []string{"otp=example", "AGENT_DESK_NOTICE example"} {
		var i inputs
		i.remember(contract.Command{Actor: "a", Fields: map[string]string{"event": "UserPromptSubmit", "turnId": "t", "prompt": prompt}})
		if len(i.turns) != 0 {
			t.Fatal("excluded prompt retained")
		}
	}
}

func TestChatCandidateValidity(t *testing.T) {
	t.Parallel()
	var i inputs
	i.remember(contract.Command{Actor: "a", Fields: map[string]string{"event": "UserPromptSubmit", "turnId": "t", "prompt": "reply"}})
	v := i.turns["a/t"]
	v.revision = "1"
	i.links["q"] = v
	c := contract.Command{Actor: "user", Op: "answer", Fields: map[string]string{"questionId": "q", "chatCandidate": "different", "expectedRevision": "1", "text": "reply"}}
	if i.confirmed(c) {
		t.Fatal("accepted a different turn")
	}
	c.Fields["chatCandidate"] = v.id
	if !i.confirmed(c) || v.preview(map[string]any{"draft": "reply"}) != "reply" {
		t.Fatal("missing matching draft")
	}
	v.expires = time.Time{}
	i.links["q"] = v
	if i.confirmed(c) {
		t.Fatal("accepted expired turn")
	}
}

package composition

import (
	"agent-desk/internal/contract"
	"testing"
)

func TestChatConfirmation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ text, channel string }{{"original", "chat"}, {"other", "panel"}} {
		t.Run(tc.channel, func(t *testing.T) {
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
			pub := call(contract.Command{Actor: "a", Op: "publish", Key: "1", Fields: map[string]string{"topicKey": "t", "questionKey": "q", "impact": "decision", "text": "Pick one"}})
			id := pub["questionId"].(string)
			call(contract.Command{Actor: "a", Op: "observe", Key: "2", Fields: map[string]string{"connectionId": "test", "event": "UserPromptSubmit", "turnId": "test", "prompt": "original"}})
			call(contract.Command{Actor: "a", Op: "chatAnswer", Key: "3", Fields: map[string]string{"questionId": id, "turnId": "test", "expectedRevision": "1"}})
			read := contract.Command{Actor: "a", Op: "check_answers"}
			if len(call(read)["answers"].([]map[string]any)) != 0 {
				t.Fatal("unconfirmed input recorded")
			}
			call(contract.Command{Actor: "user", Op: "answer", Key: "4", Fields: map[string]string{"questionId": id, "text": tc.text, "expectedRevision": "1", "draftRevision": "0"}})
			if call(read)["answers"].([]map[string]any)[0]["channel"] != tc.channel {
				t.Fatal("wrong origin")
			}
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

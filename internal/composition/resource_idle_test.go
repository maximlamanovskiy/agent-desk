package composition

import (
	"agent-desk/internal/contract"
	"crypto/rand"
	"testing"
)

func TestBlockedOwnerWithoutStop(t *testing.T) {
	t.Parallel()
	r := resourceDesk(t)
	r.event("a", "UserPromptSubmit", "test")
	r.must(resourceCommand("a", "acquireResource", map[string]string{"reason": "Review"}))
	q := r.must(contract.Command{Actor: "a", Op: "publish", Key: rand.Text(), Fields: map[string]string{"questionKey": "ask", "topicKey": "topic", "impact": "blocking", "text": "Proceed?"}})
	id := q["questionId"].(string)
	setTime := func(query string) {
		t.Helper()
		if _, err := r.DB.ExecContext(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	setTime("UPDATE desk_connections SET seen=datetime(unixepoch()-600,'unixepoch') WHERE thread='a'")
	r.requireIdle(false)
	setTime("UPDATE q_blocked SET asked=unixepoch()-301")
	r.requireIdle(true)
	r.must(contract.Command{Actor: "user", Op: "answer", Key: rand.Text(), Fields: map[string]string{"questionId": id, "text": "yes", "expectedRevision": "1", "draftRevision": "0"}})
	r.requireIdle(false)
	r.must(contract.Command{Actor: "a", Op: "clarify", Key: rand.Text(), Fields: map[string]string{"questionId": id, "text": "Confirm?", "expectedRevision": "2"}})
	setTime("UPDATE q_blocked SET asked=unixepoch()-301")
	r.requireIdle(true)
	setTime("UPDATE desk_connections SET seen=datetime(unixepoch()-300,'unixepoch') WHERE thread='a'")
	r.requireIdle(false)
}

func (r resourceFixture) requireIdle(want bool) {
	r.Helper()
	page := r.must(contract.Command{Actor: "user", Op: "resources"})
	claims := page["resources"].([]map[string]any)[0]["claims"].([]map[string]any)
	if len(claims) != 1 || claims[0]["idle"] != want {
		r.Fatalf("idle want %v, claims %v", want, claims)
	}
}

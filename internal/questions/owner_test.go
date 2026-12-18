package questions

import "testing"

func TestCountExcludesArchivedOpenQuestions(t *testing.T) {
	t.Parallel()
	d := desk{t, open(t, Schema)}
	d.publish()
	d.run("owner", "publish", fields{"topicKey": "other", "questionKey": "other", "impact": "later", "text": "old?"})
	if _, err := d.db.ExecContext(t.Context(), "UPDATE q_topics SET archived=1 WHERE topic_key='other'"); err != nil {
		t.Fatal(err)
	}
	tx, err := d.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	n, err := Count(t.Context(), tx, "owner")
	if err != nil || n != 1 {
		t.Fatalf("expected one active question, got %d: %v", n, err)
	}
}

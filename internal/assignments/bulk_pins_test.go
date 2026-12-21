package assignments

import (
	"agent-desk/internal/contract"
	"fmt"
	"testing"
)

func TestBulkPinsAcrossPages(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	tx := journal(t)
	if err := RegisterDispatcher(ctx, tx, "d"); err != nil {
		t.Fatal(err)
	}
	open := map[string]int64{"d": 1}
	for n := range 51 {
		open[fmt.Sprintf("w%02d", n)] = 1
	}
	call := func(c contract.Command) contract.Result {
		t.Helper()
		result, err := BulkPins(ctx, tx, c, open)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	first := call(command("d", "independent"))
	last := call(command("d", "independent", "cursor", first["cursor"].(string)))
	if last["snapshot"] != first["snapshot"] || last["sessionIds"].([]string)[0] != "w50" {
		t.Fatal(last)
	}
	request := call(command("d", "requestPins", "snapshot", last["snapshot"].(string), "batchId", "b"))
	result := call(command("user", "decidePins", "decision", "pin", "reference", request["reference"].(string)))
	if result["pinned"] != int64(51) {
		t.Fatal(result)
	}
}

func TestExpiredPinRequest(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	tx := journal(t)
	if err := RegisterDispatcher(ctx, tx, "d"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO pin_requests VALUES('old','d',1,'w',1,unixepoch()-1)"); err != nil {
		t.Fatal(err)
	}
	_, err := BulkPins(ctx, tx, command("user", "decidePins", "decision", "pin", "reference", "old"), map[string]int64{"d": 1, "w": 1})
	if err == nil || err.Error() != "stale_revision" {
		t.Fatal(err)
	}
}

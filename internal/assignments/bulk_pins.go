package assignments

import (
	"agent-desk/internal/contract"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
)

const independent = `SELECT key,value FROM json_each(?1) c
 WHERE key NOT IN ('','user')
 AND NOT EXISTS(SELECT 1 FROM dispatchers WHERE id=c.key)
 AND NOT EXISTS(SELECT 1 FROM assignment_pins WHERE worker=c.key)
 AND NOT EXISTS(SELECT 1 FROM assignment_latest WHERE active AND c.key IN(worker,successor))`

func BulkPins(ctx context.Context, tx *sql.Tx, c contract.Command, open map[string]int64) (contract.Result, error) {
	if c.Op == "decidePins" {
		if c.Actor != "user" {
			return nil, contract.Fail("forbidden")
		}
		return decidePins(ctx, tx, c.Fields, open)
	}
	ok, err := IsDispatcher(ctx, tx, c.Actor)
	if err != nil {
		return nil, err
	}
	if !ok || open[c.Actor] == 0 {
		return nil, contract.Fail("forbidden")
	}
	candidates, err := available(ctx, tx, open)
	if err != nil {
		return nil, err
	}
	return pinRequestOpts{c.Actor, open[c.Actor], candidates}.process(ctx, tx, c)
}

func (p pinRequestOpts) process(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	candidates := p.candidates
	raw, err := json.Marshal([]any{p.dispatcher, p.generation, candidates})
	if err != nil {
		return nil, err
	}
	snapshot := fmt.Sprintf("%x", sha256.Sum256(raw))
	if c.Op == "independent" {
		return previewPins(c.Fields["cursor"], snapshot, candidates)
	}
	if c.Op != "requestPins" || !required(c.Fields, "snapshot", "batchId") {
		return nil, contract.Fail("invalid_request")
	}
	if c.Fields["snapshot"] != snapshot || len(candidates) == 0 {
		return nil, contract.Fail("stale_revision")
	}
	return requestPins(ctx, tx, p)
}

func available(ctx context.Context, tx *sql.Tx, open map[string]int64) (map[string]int64, error) {
	raw, err := json.Marshal(open)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, independent, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]int64{}
	for rows.Next() {
		var id string
		var version int64
		if err := rows.Scan(&id, &version); err != nil {
			return nil, err
		}
		result[id] = version
	}
	return result, rows.Err()
}

func previewPins(cursor, snapshot string, candidates map[string]int64) (contract.Result, error) {
	offset, err := strconv.Atoi(cursor)
	if cursor != "" && (err != nil || offset < 0 || offset > len(candidates)) {
		return nil, contract.Fail("invalid_request")
	}
	ids := make([]string, 0, len(candidates))
	for id := range candidates {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	r := contract.Result{"snapshot": snapshot, "count": len(ids)}
	end := min(offset+50, len(ids))
	if end < len(ids) {
		r["cursor"] = strconv.Itoa(end)
	}
	r["sessionIds"] = ids[offset:end]
	return r, nil
}

type pinRequestOpts struct {
	dispatcher string
	generation int64
	candidates map[string]int64
}

func requestPins(ctx context.Context, tx *sql.Tx, p pinRequestOpts) (contract.Result, error) {
	if _, err := tx.ExecContext(ctx, "DELETE FROM pin_requests WHERE dispatcher=? OR expires<=unixepoch()", p.dispatcher); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(p.candidates)
	if err != nil {
		return nil, err
	}
	ref := rand.Text()
	_, err = tx.ExecContext(ctx, `INSERT INTO pin_requests
 SELECT ?1,?2,?3,key,value,unixepoch()+600 FROM json_each(?4)`, ref, p.dispatcher, p.generation, string(raw))
	return contract.Result{"confirmationRequired": true, "reference": ref, "count": len(p.candidates)}, err
}

func decidePins(ctx context.Context, tx *sql.Tx, f map[string]string, open map[string]int64) (contract.Result, error) {
	ref := f["reference"]
	var dispatcher string
	var generation int64
	err := tx.QueryRowContext(ctx, "SELECT dispatcher,generation FROM pin_requests WHERE ref=? AND expires>unixepoch() LIMIT 1", ref).Scan(&dispatcher, &generation)
	if err == sql.ErrNoRows {
		return nil, contract.Fail("stale_revision")
	}
	if err != nil {
		return nil, err
	}
	result := contract.Result{"dispatcherId": dispatcher}
	switch f["decision"] {
	case "pin":
		if open[dispatcher] != generation {
			return nil, contract.Fail("stale_revision")
		}
		count, err := applyPins(ctx, tx, ref, open)
		if err != nil {
			return nil, err
		}
		result["pinned"] = count
	case "decline":
		result["declined"] = true
	default:
		return nil, contract.Fail("invalid_request")
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM pin_requests WHERE ref=?", ref)
	return result, err
}

func applyPins(ctx context.Context, tx *sql.Tx, ref string, open map[string]int64) (int64, error) {
	raw, err := json.Marshal(open)
	if err != nil {
		return 0, err
	}
	r, err := tx.ExecContext(ctx, `WITH eligible AS (`+independent+`)
 INSERT INTO assignment_pins(worker,dispatcher)
 SELECT worker,dispatcher FROM pin_requests p JOIN eligible ON worker=key AND worker_generation=value
 JOIN dispatchers d ON d.id=p.dispatcher WHERE ref=?2`, string(raw), ref)
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

func pendingPins(ctx context.Context, tx *sql.Tx, result contract.Result) error {
	rows, err := tx.QueryContext(ctx, `SELECT ref,dispatcher,json_group_array(worker ORDER BY worker)
 FROM pin_requests WHERE expires>unixepoch() GROUP BY ref,dispatcher ORDER BY dispatcher`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var pending []map[string]any
	for rows.Next() {
		var ref, dispatcher, raw string
		if err := rows.Scan(&ref, &dispatcher, &raw); err != nil {
			return err
		}
		var ids []string
		if err := json.Unmarshal([]byte(raw), &ids); err != nil {
			return err
		}
		pending = append(pending, map[string]any{"reference": ref, "dispatcherId": dispatcher, "sessionIds": ids})
	}
	result["pinRequests"] = pending
	return rows.Err()
}

package composition

import (
	"agent-desk/internal/assignments"
	"agent-desk/internal/contract"
	"agent-desk/internal/messaging"
	"agent-desk/internal/questions"
	"agent-desk/internal/sessions"
	"agent-desk/internal/storage"
	"context"
	"database/sql"
)

func (d *Desk) dispatch(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	switch c.Op {
	case "promoteDispatcher", "ownership", "independent", "requestPins", "decidePins":
		return d.role(ctx, tx, c)
	case "resources", "createResource", "setResourceLimit", "deleteResource", "resourceRun", "resourceDone", "acquireResource", "releaseResource":
		return d.resource(ctx, tx, c)

	case "assignments", "grant", "pin", "detach", "assign", "resume", "replace", "report", "transfer", "amend", "cancel", "review", "continue":
		return d.assignment(ctx, tx, c)
	case "receipts", "pending", "deliveries", "acknowledge", "retry":
		return messaging.Apply(ctx, tx, c)
	case "setLanguage", "storage", "cleanup", "previewCleanup", "retention":
		return storage.Apply(ctx, tx, c)
	case "recoverClaim", "reconcileLaunch", "observe", "startDispatcher", "sessions", "operation":
		return d.session(ctx, tx, c)
	default:
		return questions.Apply(ctx, tx, c)
	}
}
func (d *Desk) assignment(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	r, e := assignments.Apply(ctx, tx, c)
	if e != nil {
		return nil, e
	}
	if c.Op == "assignments" && c.Actor == "user" {
		ids, _ := r["dispatchers"].([]string)
		r["dispatchers"], e = sessions.ConnectedIDs(ctx, tx, ids)
		return r, e
	}
	if c.Op == "cancel" && r["workerId"] == "" {
		return cancelLaunch(ctx, tx, c, r)
	}
	if r["stage"] != "reserved" {
		return r, e
	}
	return d.launch(ctx, tx, c, r)
}
func (d *Desk) launch(ctx context.Context, tx *sql.Tx, c contract.Command, r contract.Result) (contract.Result, error) {
	var op contract.Result
	var e error
	if c.Op == "replace" {
		op, e = d.Runtime.Replace(ctx, tx, contract.Command{Op: "assign", Actor: r["dispatcherId"].(string), Fields: c.Fields})
	} else {
		op, e = d.Runtime.Reserve(ctx, tx, c)
	}
	if e != nil {
		return nil, e
	}
	r["operationId"] = op["operationId"]
	if c.Op == "replace" {
		r["status"] = op["status"]
	}
	return r, nil
}
func (d *Desk) session(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if c.Op == "operation" {
		c.Op = "launchStatus"
	}
	r, e := d.Runtime.Apply(ctx, tx, c)
	if e != nil {
		return nil, e
	}
	if id, _ := r["registerDispatcher"].(string); id != "" {
		return r, assignments.RegisterDispatcher(ctx, tx, id)
	}
	if id, _ := r["bindAssignment"].(string); id != "" {
		return assignments.BindWorker(ctx, tx, id, c.Actor)
	}
	if c.Op == "sessions" {
		return r, decorate(ctx, tx, r)
	}
	return r, nil
}
func decorate(ctx context.Context, tx *sql.Tx, r contract.Result) error {
	rows, _ := r["sessions"].([]map[string]any)
	seen := map[any]bool{}
	for _, r := range rows {
		seen[r["sessionId"]] = true
	}
	for _, row := range rows {
		id, _ := row["sessionId"].(string)
		owner, e := assignments.Owner(ctx, tx, id)
		if e != nil {
			return e
		}
		dispatcher, e := assignments.IsDispatcher(ctx, tx, id)
		if e != nil {
			return e
		}
		count, e := questions.Count(ctx, tx, id)
		if e != nil {
			return e
		}
		row["questionCount"] = count
		row["owner"], row["role"] = owner, "independent"
		if dispatcher {
			row["role"] = "dispatcher"
		} else if owner != "" {
			row["role"] = "worker"
			row["externalOwner"] = !seen[owner]
		}
	}
	return groupOwners(ctx, tx, r, rows)
}

func ownership(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	dispatcher, err := assignments.IsDispatcher(ctx, tx, c.Actor)
	if err != nil {
		return nil, err
	}
	if !dispatcher {
		return nil, contract.Fail("forbidden")
	}
	id, e := assignments.Owner(ctx, tx, c.Fields["workerId"])
	return contract.Result{"dispatcherId": id}, e
}

func (d *Desk) promote(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if c.Actor != "user" {
		return nil, contract.Fail("forbidden")
	}
	id := c.Fields["sessionId"]
	if e := sessions.Connected(ctx, tx, id); e != nil {
		return nil, e
	}
	if e := assignments.RegisterDispatcher(ctx, tx, id); e != nil {
		return nil, e
	}
	if e := d.Runtime.Bind(ctx, tx, c); e != nil {
		return nil, e
	}
	return contract.Result{"sessionId": id, "role": "dispatcher"}, nil
}

func (d *Desk) role(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if c.Op == "ownership" {
		return ownership(ctx, tx, c)
	}
	if c.Op == "promoteDispatcher" {
		return d.promote(ctx, tx, c)
	}
	open, err := sessions.OpenGenerations(ctx, tx)
	if err != nil {
		return nil, err
	}
	return assignments.BulkPins(ctx, tx, c, open)
}

func cancelLaunch(ctx context.Context, tx *sql.Tx, c contract.Command, r contract.Result) (contract.Result, error) {
	id := c.Fields["assignmentId"]
	stopped, err := sessions.CancelQueued(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if stopped {
		return assignments.CancelReserved(ctx, tx, id)
	}
	return r, nil
}

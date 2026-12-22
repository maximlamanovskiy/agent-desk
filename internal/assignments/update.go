package assignments

import (
	"agent-desk/internal/assignments/models"
	"agent-desk/internal/contract"
	"agent-desk/internal/questions"
	"context"
	"database/sql"
	"strconv"
	"time"
)

func update(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	a, err := read(ctx, tx, c.Fields["assignmentId"])
	if err != nil {
		return nil, err
	}
	if err := authorize(a, c); err != nil {
		return nil, err
	}
	if c.Op == "transfer" {
		if !required(c.Fields, "workerId") {
			return nil, contract.Fail("invalid_request")
		}
		candidate := a
		candidate.Worker, candidate.CreatedWorker = c.Fields["workerId"], false
		if err := claim(ctx, tx, candidate); err != nil {
			return nil, err
		}
	}
	next, target, err := transition(a, c)
	if err != nil {
		return nil, err
	}
	if err := checkQuestion(ctx, tx, next); err != nil {
		return nil, err
	}
	next.ResumeRequested = c.Op == "resume"
	r, e := save(ctx, tx, next, target)
	recipients(r, c, a, next)
	return r, e
}

func checkQuestion(ctx context.Context, tx *sql.Tx, a models.Assignment) error {
	if a.QuestionID == "" {
		return nil
	}
	owner, err := questions.Owner(ctx, tx, a.QuestionID)
	if err != nil {
		return err
	}
	if owner != a.Worker && owner != a.Dispatcher {
		return contract.Fail("forbidden")
	}
	return nil
}

func authorize(a models.Assignment, c contract.Command) error {
	allowed := map[string]bool{
		"resume":   c.Actor == a.Dispatcher,
		"replace":  c.Actor == "user",
		"amend":    c.Actor == a.Worker || c.Actor == "user",
		"report":   c.Actor == a.Worker || c.Actor == a.Successor,
		"review":   c.Actor == a.Dispatcher,
		"continue": c.Actor == a.Dispatcher,
		"transfer": c.Actor == a.Dispatcher || c.Actor == "user",
		"cancel":   c.Actor == a.Dispatcher || c.Actor == "user",
	}
	if !allowed[c.Op] {
		return contract.Fail("forbidden")
	}
	if strconv.Itoa(a.Revision) != c.Fields["expectedRevision"] {
		return contract.Fail("stale_revision")
	}
	return validateStage(a.Stage, c)
}

func validateStage(stage string, c contract.Command) error {
	switch stage {
	case accepted, cancelled, failed:
		return contract.Fail("invalid_transition")
	case awaitingDecision:
		if c.Op == "cancel" || c.Op == "continue" || (c.Op == "review" && c.Fields["decision"] == accepted) {
			return nil
		}
		return contract.Fail("invalid_transition")
	}
	return nil
}

func transition(a models.Assignment, c contract.Command) (models.Assignment, string, error) {
	invalid := contract.Fail("invalid_transition")
	a.Actor, a.Note = c.Actor, c.Fields["note"]
	if c.Op == "cancel" && a.Stage != cancelling {
		if !required(c.Fields, "note") {
			return a, "", contract.Fail("invalid_request")
		}
		a.Stage, a.Successor = cancelling, ""
		return a, a.Worker, nil
	}
	if c.Op == "report" {
		return report(a, c)
	}
	if a.Stage == reserved || a.Stage == cancelling || a.Successor != "" {
		return a, "", invalid
	}
	return change(a, c)
}

func change(a models.Assignment, c contract.Command) (models.Assignment, string, error) {
	f := c.Fields
	switch c.Op {
	case "resume", "replace":
		return recoverWorker(a, c)
	case "transfer":
		a.Successor = f["workerId"]
		return a, a.Successor, nil
	case "continue":
		if a.Stage != awaitingDecision {
			return a, "", contract.Fail("invalid_transition")
		}
		return amend(a, f, a.Worker)
	case "amend":
		return amend(a, f, a.Dispatcher)
	case "review":
		return decide(a, f)
	}
	return a, "", contract.Fail("invalid_transition")
}

func amend(a models.Assignment, f map[string]string, target string) (models.Assignment, string, error) {
	if !required(f, "task", "constraints", "criterion", "note") {
		return a, "", contract.Fail("invalid_request")
	}
	if a.Task == f["task"] && a.Constraints == f["constraints"] && a.Criterion == f["criterion"] {
		return a, "", contract.Fail("invalid_transition")
	}
	a.TermsVersion++
	a.Task, a.Constraints, a.Criterion = f["task"], f["constraints"], f["criterion"]
	if a.Stage == review || a.Stage == awaitingDecision {
		a.Stage = working
	}
	return a, target, nil
}

func decide(a models.Assignment, f map[string]string) (models.Assignment, string, error) {
	if a.Stage != review && a.Stage != awaitingDecision {
		return a, "", contract.Fail("invalid_transition")
	}
	switch f["decision"] {
	case accepted:
		a.Stage = accepted
	case awaitingDecision, "returned":
		if !required(f, "note") {
			return a, "", contract.Fail("invalid_request")
		}
		if f["decision"] == awaitingDecision {
			a.Stage, a.Due, a.QuestionID = awaitingDecision, "", ""
			return a, "", nil
		}
		a.Stage = working
	default:
		return a, "", contract.Fail("invalid_request")
	}
	return a, a.Worker, nil
}

func report(a models.Assignment, c contract.Command) (models.Assignment, string, error) {
	f := c.Fields
	if a.Successor != "" {
		if a.Successor != c.Actor || f["status"] != delivered {
			return a, "", contract.Fail("invalid_transition")
		}
		a.Worker, a.Successor, a.CreatedWorker = c.Actor, "", false
		a.Stage, a.Reason, a.QuestionID = delivered, "", ""
		return a, a.Dispatcher, nil
	}
	if a.Stage == cancelling && f["status"] == cancelled {
		a.Stage, a.Reason, a.QuestionID = cancelled, "", ""
		return a, a.Dispatcher, nil
	}
	if err := progress(&a, f); err != nil {
		return a, "", err
	}
	err := setDue(&a, f["due"])
	return a, a.Dispatcher, err
}

func progress(a *models.Assignment, f map[string]string) error {
	status := f["status"]
	a.Reason, a.QuestionID = "", f["questionId"]
	switch {
	case a.Stage == prepared && status == delivered, a.Stage == delivered && status == working:
		a.Stage = status
	case a.Stage == working:
		return workingReport(a, f)
	default:
		return contract.Fail("invalid_transition")
	}
	return nil
}

func workingReport(a *models.Assignment, f map[string]string) error {
	field := map[string]string{review: "note", "blocked": "note", "question": "questionId"}[f["status"]]
	if field != "" && !required(f, field) {
		return contract.Fail("invalid_request")
	}
	switch f["status"] {
	case working:
	case review:
		a.Stage = review
	case "blocked", "question":
		a.Reason = f["status"]
	default:
		return contract.Fail("invalid_transition")
	}
	return nil
}

func setDue(a *models.Assignment, due string) error {
	if due == "" {
		return nil
	}
	date, err := time.Parse(time.RFC3339, due)
	if err != nil {
		return contract.Fail("invalid_request")
	}
	a.Due = date.UTC().Format(time.RFC3339Nano)
	return nil
}

func recipients(r contract.Result, c contract.Command, before, after models.Assignment) {
	if r == nil {
		return
	}
	switch {
	case c.Op == "amend" && c.Actor == "user":
		r["alsoNotify"] = before.Worker
	case c.Op == "transfer":
		r["alsoNotify"] = before.Worker
		r["extraSubject"] = "handoff_pending"
	case before.Worker != after.Worker && after.Worker != "":
		r["alsoNotify"] = before.Worker
		r["extraSubject"] = "handoff_complete"
	}
}

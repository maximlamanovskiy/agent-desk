package assignments

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"agent-desk/internal/assignments/models"
	"agent-desk/internal/contract"
)

func Import(ctx context.Context, tx *sql.Tx, old *sql.DB) error {
	rows, err := old.QueryContext(ctx, `SELECT a.id,a.dispatcher,a.executor,a.executor_name,a.title,a.task,a.criterion,
 r.revision,r.actor,r.event_key,r.status,r.note,coalesce(r.due,''),coalesce(r.question_id,''),r.created,r.request
 FROM assignments a FULL OUTER JOIN reports r ON r.assignment_id=a.id ORDER BY a.id,r.revision`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	var previous models.Assignment
	for rows.Next() {
		a, err := legacy(rows, previous)
		if err != nil {
			return err
		}
		if err = checkQuestion(ctx, tx, a); err != nil {
			return fmt.Errorf("assignment %s revision %d question mismatch: %w", a.ID, a.Revision, err)
		}
		if err = importRevision(ctx, tx, a); err != nil {
			return fmt.Errorf("assignment %s revision %d: %w", a.ID, a.Revision, err)
		}
		previous = a
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return verifyOwners(ctx, tx)
}

func legacy(rows *sql.Rows, previous models.Assignment) (models.Assignment, error) {
	var a models.Assignment
	var status string
	err := rows.Scan(&a.ID, &a.Dispatcher, &a.Worker, &a.LegacyName, &a.Title, &a.Task, &a.Criterion,
		&a.Revision, &a.Actor, &a.LegacyKey, &status, &a.Note, &a.Due, &a.QuestionID, &a.Created, &a.LegacyRequest)
	if err != nil {
		return a, fmt.Errorf("read assignment and linked report: %w", err)
	}
	if contract.ContainsSensitive([]any{a.ID, a.Dispatcher, a.Worker, a.LegacyName, a.Title, a.Task, a.Criterion, a.Actor, a.LegacyKey, status, a.Note, a.Due, a.QuestionID, a.Created, a.LegacyRequest}) {
		return a, errors.New("protected legacy report")
	}
	if invalidOwner(a) {
		return a, fmt.Errorf("assignment %s owner mismatch", a.ID)
	}
	if previous.ID != a.ID {
		previous = models.Assignment{Stage: prepared}
	}
	if previous.Revision+1 != a.Revision {
		return a, fmt.Errorf("assignment %s missing revision %d", a.ID, previous.Revision+1)
	}
	a.TaskID = a.ID
	a.TermsVersion = 1
	a.Stage, a.Reason, err = legacyStage(status, previous.Stage)
	return a, err
}

func legacyStage(status, prior string) (string, string, error) {
	switch status {
	case "blocked", "question":
		return prior, status, nil
	case prepared, working, review, accepted, cancelled:
		return status, "", nil
	default:
		return "", "", errors.New("unsupported legacy report status")
	}
}

func importRevision(ctx context.Context, tx *sql.Tx, a models.Assignment) error {
	if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO dispatchers VALUES(?)", a.Dispatcher); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO assignment_tasks VALUES(?,?,0)", a.TaskID, a.Dispatcher); err != nil {
		return err
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO assignment_reports VALUES(?,?,?)", a.ID, a.Revision, string(raw)); err != nil {
		return err
	}
	matches, err := exists(ctx, tx, "SELECT snapshot=? FROM assignment_reports WHERE id=? AND revision=?", string(raw), a.ID, a.Revision)
	if err != nil {
		return err
	}
	if !matches {
		return contract.Fail("stale_revision")
	}
	return nil
}

func verifyOwners(ctx context.Context, tx *sql.Tx) error {
	var worker string
	err := tx.QueryRowContext(ctx, `SELECT worker FROM assignment_latest WHERE active GROUP BY worker
 HAVING count(*)>1 OR worker IN (SELECT id FROM dispatchers)
 OR worker IN (SELECT worker FROM assignment_pins WHERE dispatcher<>assignment_latest.dispatcher)`).Scan(&worker)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("conflicting assignment owners for worker %s", worker)
}

func invalidOwner(a models.Assignment) bool {
	return a.ID == "" || a.Dispatcher == "" || a.Worker == "" || a.Dispatcher == a.Worker || a.Actor != a.Worker && a.Actor != a.Dispatcher
}

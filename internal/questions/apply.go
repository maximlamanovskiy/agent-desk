package questions

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"agent-desk/internal/contract"
)

type operation struct {
	contract.Command
	tx *sql.Tx
}

func Apply(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if strings.TrimSpace(c.Actor) == "" {
		return nil, contract.Fail("forbidden")
	}
	op := operation{c, tx}
	result, err := op.dispatch(ctx)
	if err != nil {
		return nil, err
	}
	if id, ok := result["questionId"].(string); ok {
		err = op.updateBlocking(ctx, id)
	}
	return result, err
}

func (op operation) dispatch(ctx context.Context) (contract.Result, error) {
	switch op.Op {
	case "questions":
		return op.list(ctx)
	case "archive", "restore", "archiveResolved":
		return op.archive(ctx)
	case "answer", "draft", "chatAnswer", "clarify", "resolve", "dismissQuestion":
		return op.change(ctx)
	case "publish":
		return op.publish(ctx)
	case "check_answers":
		return op.pending(ctx)
	case "acknowledge_answer":
		return op.ack(ctx)
	default:
		return nil, contract.Fail("invalid_request")
	}
}

func checkRevision(value string, revision int) error {
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 {
		return contract.Fail("invalid_request")
	}
	if n != revision {
		return contract.Fail("stale_revision")
	}
	return nil
}

func (op operation) touch(ctx context.Context, topic string) error {
	_, err := op.tx.ExecContext(ctx, "UPDATE q_topics SET archived=0,revision=revision+1 WHERE id=?", topic)
	return err
}

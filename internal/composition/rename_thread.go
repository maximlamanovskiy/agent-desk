package composition

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/sessions"
	"context"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var threadID = regexp.MustCompile("^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$")

func (d *Desk) renameThread(ctx context.Context, c contract.Command) (contract.Result, error) {
	if d.ReadOnly || c.Actor != "user" || d.RenameThread == nil {
		return nil, contract.Fail("forbidden")
	}
	if err := validate(c); err != nil {
		return nil, err
	}
	id, name := c.Fields["sessionId"], strings.TrimSpace(c.Fields["name"])
	if !validName(name) {
		return nil, contract.Fail("invalid_name")
	}
	if err := d.checkThread(ctx, id); err != nil {
		return nil, err
	}
	if err := d.RenameThread(ctx, id, name); err != nil {
		return nil, err
	}
	return contract.Result{"ok": true}, nil
}

func validName(name string) bool {
	return name != "" && utf8.ValidString(name) && utf8.RuneCountInString(name) <= 128 && strings.IndexFunc(name, unicode.IsControl) < 0
}

func (d *Desk) checkThread(ctx context.Context, id string) error {
	if !threadID.MatchString(id) {
		return contract.Fail("invalid_request")
	}
	tx, err := d.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	return sessions.Connected(ctx, tx, id)
}

package resources

import (
	"agent-desk/internal/contract"
	"context"
	"database/sql"
	"strconv"
)

func manage(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	if !canManage(c) {
		return nil, contract.Fail("forbidden")
	}
	name := c.Fields["name"]
	if c.Op != "createResource" {
		if err := checkRevision(ctx, tx, c); err != nil {
			return nil, err
		}
	}
	if c.Op == "deleteResource" {
		return remove(ctx, tx, name)
	}
	return save(ctx, tx, c)
}

func checkRevision(ctx context.Context, tx *sql.Tx, c contract.Command) error {
	expected, err := strconv.ParseUint(c.Fields["expectedRevision"], 10, 53)
	if err != nil {
		return contract.Fail("invalid_request")
	}
	current, err := detail(ctx, tx, c.Fields["name"])
	if err != nil {
		return err
	}
	if current["revision"] != int64(expected) {
		return contract.Fail("stale_revision")
	}
	return nil
}

func save(ctx context.Context, tx *sql.Tx, c contract.Command) (contract.Result, error) {
	name := c.Fields["name"]
	limit, err := capacity(c)
	if err != nil {
		return nil, err
	}
	if c.Op == "createResource" {
		if !validText(c.Fields["description"]) {
			return nil, contract.Fail("invalid_request")
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO resources(name, description, capacity) VALUES(?,?,?) ON CONFLICT(name) DO NOTHING", name, c.Fields["description"], limit)
	} else {
		_, err = tx.ExecContext(ctx, "UPDATE resources SET capacity=?, revision=random() & 9007199254740991 WHERE name=?", limit, name)
	}
	if err != nil {
		return nil, err
	}
	return detail(ctx, tx, name)
}

func detail(ctx context.Context, tx *sql.Tx, name string) (contract.Result, error) {
	var description string
	var limit int
	var revision int64
	err := tx.QueryRowContext(ctx, "SELECT description,capacity,revision FROM resources WHERE name=?", name).Scan(&description, &limit, &revision)
	if err == sql.ErrNoRows {
		return nil, contract.Fail("not_found")
	}
	return contract.Result{"name": name, "description": description, "limit": limit, "revision": revision}, err
}

func remove(ctx context.Context, tx *sql.Tx, name string) (contract.Result, error) {
	var used bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM resource_claims WHERE name=?)", name).Scan(&used); err != nil {
		return nil, err
	}
	if used {
		return nil, contract.Fail("capacity_reached")
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM resources WHERE name=?", name)
	return contract.Result{"deleted": name}, err
}

func capacity(c contract.Command) (int64, error) {
	if c.Actor != "user" {
		return 1, nil
	}
	n, err := strconv.ParseInt(c.Fields["limit"], 10, 32)
	if err != nil || n < 1 {
		return 0, contract.Fail("invalid_request")
	}
	return n, nil
}

func canManage(c contract.Command) bool {
	return c.Actor == "user" || (c.Op == "createResource" && len(c.Fields) == 2)
}

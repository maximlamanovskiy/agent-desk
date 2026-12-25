package main

import (
	"agent-desk/internal/composition"
	"agent-desk/internal/contract"
	"agent-desk/internal/panels"
	"agent-desk/internal/web"
	"context"
	"encoding/json"
	"io"
	"net"
	"strings"
	"time"
)

type socket string
type reply struct {
	Result contract.Result
	Error  string
}
type handler struct {
	desk    *composition.Desk
	ui      *web.Server
	address string
}

func (s socket) call(ctx context.Context, c contract.Command) (contract.Result, error) {
	dialer := net.Dialer{Timeout: 2 * time.Second}
	conn, e := dialer.DialContext(ctx, "unix", string(s))
	if e != nil {
		return nil, contract.Fail("unavailable")
	}
	defer conn.Close()
	deadline := time.Now().Add(8 * time.Second)
	if end, ok := ctx.Deadline(); ok && end.Before(deadline) {
		deadline = end
	}
	if e = conn.SetDeadline(deadline); e != nil {
		return nil, e
	}
	if e = json.NewEncoder(conn).Encode(c); e != nil {
		return nil, contract.Fail("unavailable")
	}
	var r reply
	d := json.NewDecoder(conn)
	d.UseNumber()
	if e = d.Decode(&r); e != nil {
		return nil, contract.Fail("unavailable")
	}
	if r.Error != "" {
		return nil, contract.Fail(r.Error)
	}
	return r.Result, nil
}
func (h handler) handle(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	if conn.SetDeadline(time.Now().Add(8*time.Second)) != nil {
		return
	}
	var c contract.Command
	decoder := json.NewDecoder(io.LimitReader(conn, 256<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&c) != nil {
		return
	}
	result, e := h.route(ctx, c)
	r := reply{Result: result}
	if e != nil {
		r.Error = safe(e)
		r.Result = nil
	}
	_ = json.NewEncoder(conn).Encode(r)
}
func safe(err error) string {
	switch err.Error() {
	case "host_unavailable", "target_required", "capacity_reached", "launch_disabled", "not_found", "unavailable", "stale_revision", "invalid_request", "forbidden", "invalid_transition", "duplicate_key", "confirmation_required":
		return err.Error()
	}
	return "unavailable"
}
func (h handler) route(ctx context.Context, c contract.Command) (contract.Result, error) {
	switch c.Op {
	case "recoverClaim":
		return nil, contract.Fail("forbidden")
	case "ticket":
		return h.ticket(c.Fields)
	case "status":
		return contract.Result{"version": "1", "available": true, "readOnly": h.desk.ReadOnly, "hosts": h.desk.Runtime.Options()}, nil
	}
	if c.Actor == "user" || strings.TrimSpace(c.Actor) == "" {
		return nil, contract.Fail("forbidden")
	}
	return h.desk.Call(ctx, c)
}

func (h handler) ticket(fields map[string]string) (contract.Result, error) {
	code := h.ui.Ticket()
	if fields["action"] == "open" {
		file, err := panels.BrowserFile(panels.Page{Origin: h.address, Section: fields["section"], Code: code})
		if err != nil {
			return nil, err
		}
		if file != "" {
			return contract.Result{"pageFile": file}, nil
		}
	}
	return contract.Result{"origin": h.address, "code": code}, nil
}

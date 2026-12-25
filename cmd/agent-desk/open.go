package main

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/panels"
	"context"
	"errors"
)

type PanelHost interface {
	Open(context.Context, panels.Page) error
}

func show(ctx context.Context, s socket, args []string) error {
	section := "sessions"
	if len(args) > 1 {
		section = args[1]
	}
	switch section {
	case "questions", "assignments", "history", "sessions", "resources", "settings":
	default:
		return errors.New("unknown section")
	}
	r, e := s.call(ctx, contract.Command{Op: "ticket", Fields: map[string]string{"action": args[0], "section": section}})
	if e != nil {
		return e
	}
	return display(ctx, args[0], section, r)
}
func display(ctx context.Context, action, section string, r contract.Result) error {
	var host PanelHost = panels.Browser{}
	if action == "overlay" {
		host = panels.NewAgterm()
	}
	origin, _ := r["origin"].(string)
	code, _ := r["code"].(string)
	if file, _ := r["pageFile"].(string); file != "" {
		return host.Open(ctx, panels.Page{File: file})
	}
	if origin == "" || code == "" {
		return errors.New("invalid panel ticket")
	}
	return host.Open(ctx, panels.Page{Origin: origin, Section: section, Code: code})
}

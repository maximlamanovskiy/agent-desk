package web

import (
	"agent-desk/internal/contract"
	"bytes"
	"context"
	"fmt"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"time"
)

var pages = map[string]*template.Template{"en": templates("en"), "ru": templates("ru")}

func templates(lang string) *template.Template {
	tr := func(value string) string { return translate(lang, value) }
	return template.Must(template.New("desk").Funcs(template.FuncMap{
		"language": func() string { return lang }, "tr": tr, "elapsed": elapsed,
		"label": func(key string) string { return tr(label(key)) }, "when": when, "overdue": overdue, "active": active,
	}).ParseFS(files, "templates/*.html"))
}

func render(w http.ResponseWriter, name string, value any) {
	var body bytes.Buffer
	if err := pages[w.Header().Get("Content-Language")].ExecuteTemplate(&body, name, value); err != nil {
		failure(w, err, "")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(body.Bytes())
}

func (s *Server) view(w http.ResponseWriter, r *http.Request) {
	section := r.PathValue("section")
	f, err := params(r.URL.Query(), "sessionId topicId questionId cursor archived treeCursor noticeCursor host target")
	if err != nil {
		failure(w, err, "")
		return
	}
	host, target := f["host"], f["target"]
	delete(f, "host")
	delete(f, "target")
	revision, _ := s.snapshot()
	page, err := s.read(r.Context(), section, f)
	if err != nil {
		failure(w, err, "")
		return
	}
	w.Header().Set("X-Desk-Version", strconv.FormatUint(revision, 10))
	page["hosts"] = availableHosts(page["hosts"], host, target)
	page["panelHost"] = host
	page["panelTarget"] = target
	render(w, "page", page)
}

func (s *Server) read(ctx context.Context, section string, f map[string]string) (contract.Result, error) {
	if !slices.Contains([]string{"sessions", "assignments", "questions", "history", "resources", "settings"}, section) {
		return nil, contract.Fail("not_found")
	}
	page, err := s.call(ctx, contract.Command{Actor: "user", Op: "sessions", Fields: map[string]string{"cursor": f["treeCursor"]}})
	if err != nil {
		return nil, err
	}
	page["section"] = section
	page["filter"] = f
	page["treeCursor"] = page["cursor"]
	delete(page, "cursor")
	delete(f, "treeCursor")
	details, err := s.call(ctx, sectionCommand(section, f))
	if err != nil {
		return nil, err
	}
	for k, v := range details {
		page[k] = v
	}
	if section == "sessions" {
		notices, err := s.call(ctx, contract.Command{Actor: "user", Op: "deliveries", Fields: map[string]string{"cursor": f["noticeCursor"]}})
		if err != nil {
			return nil, err
		}
		page["deliveries"] = notices["messages"]
		page["noticeCursor"] = notices["cursor"]
	}
	return page, s.populateNames(ctx, page)
}

func active(stage string) bool {
	return !slices.Contains([]string{"accepted", "cancelled", "failed"}, stage)
}

func elapsed(seconds int64) string {
	return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
}
func overdue(stage, due string) bool {
	d, e := time.Parse(time.RFC3339, due)
	return active(stage) && e == nil && time.Now().After(d)
}

func when(value string) string {
	t, e := time.Parse(time.RFC3339, value)
	if e != nil {
		return value
	}
	return t.Local().Format("02.01.2006 15:04")
}

func label(key string) string {
	labels := map[string]string{
		"resources": "Resources",
		"sessions":  "Sessions", "questions": "Questions", "assignments": "Assignments", "history": "History", "settings": "Settings",
		"blocking": "Blocking", "decision": "Decision needed", "later": "Can wait",
		"reserved": "Launching", "prepared": "Ready for handoff", "delivered": "Delivered", "working": "In progress", "review": "In review", "awaiting_decision": "Awaiting decision", "accepted": "Accepted", "cancelling": "Cancelling", "cancelled": "Cancelled", "failed": "Failed",
		"blocked": "Blocked", "question": "Awaiting answer", "agent": "Agent", "chat": "Chat", "panel": "Panel", "legacy": "Imported", "user": "User",
		"received": "Received", "pending": "Awaiting confirmation", "confirmed": "Received", "connected": "Connected", "disconnected": "Disconnected", "online": "Connected", "offline": "Disconnected", "active": "Active", "idle": "Idle", "running": "Running", "sent": "Sent", "acknowledged": "Received", "queued": "Queued", "ready": "Ready to send", "uncertain": "Delivery unconfirmed", "sending": "Sending", "unknown": "Unconfirmed",
		"dispatcher": "Dispatcher", "worker": "Worker", "independent": "Independent",
	}
	if v, ok := labels[key]; ok {
		return v
	}
	return key
}

func sectionCommand(section string, f map[string]string) contract.Command {
	cmd := contract.Command{Actor: "user", Op: section, Fields: f}
	switch section {
	case "questions":
		if f["questionId"] == "" {
			f["status"] = "open"
			f["archived"] = "false"
		}
	case "history":
		cmd.Op = "questions"
		if f["archived"] != "true" {
			f["status"] = "resolved"
			f["archived"] = "false"
		}
	case "sessions":
		cmd.Op = "assignments"
	case "resources":
		cmd.Fields = map[string]string{"cursor": f["cursor"]}
	case "settings":
		cmd.Op = "storage"
		cmd.Fields = nil
	}
	return cmd
}

func availableHosts(value any, host, target string) []map[string]any {
	options, _ := value.([]map[string]any)
	var available []map[string]any
	for _, option := range options {
		if option["needsTarget"] == true && (option["id"] != host || target == "") {
			continue
		}
		available = append(available, option)
	}
	return available
}

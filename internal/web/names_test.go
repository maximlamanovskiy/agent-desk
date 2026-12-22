package web

import (
	"agent-desk/internal/contract"
	"context"
	"net/url"
	"strings"
	"testing"
	"time"
)

const workerThread = "01900000-0000-7000-8000-0123456789ab"

func TestNameChangesInPanel(t *testing.T) {
	t.Parallel()
	s := nameServer(t)
	b := loginBrowser(t, s)
	s.Language = func(context.Context) (string, error) { return "ru", nil }
	_, changed := s.snapshot()
	go s.WatchNames(t.Context(), func(_ context.Context, ids []string) (map[string]string, error) {
		return map[string]string{ids[0]: "Codex <title>"}, nil
	})
	first := b.send("/v1/view/sessions", nil).Body.String()
	if !strings.Contains(first, "Переименовать") || !strings.Contains(first, "Скопировать ID") {
		t.Fatal(first)
	}
	select {
	case <-changed:
	case <-time.After(2 * time.Second):
		t.Fatal("missing refresh")
	}
	page := b.send("/v1/view/questions", nil).Body.String()
	if !strings.Contains(page, "<small>Codex &lt;title&gt;</small>") {
		t.Fatal(page)
	}
	checkPanelRename(t, b)
}

func checkPanelRename(t *testing.T, b browser) {
	t.Helper()
	response := b.send("/v1/actions/renameSession", url.Values{"requestId": {requestID}, "sessionId": {workerThread}, "name": {"Новое имя"}})
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	page := b.send("/v1/view/assignments", nil).Body.String()
	if !strings.Contains(page, "→ Новое имя") || !strings.Contains(page, "<strong>Новое имя</strong>") {
		t.Fatal(page)
	}
}

func TestOldReadCannotUndoRename(t *testing.T) {
	t.Parallel()
	s := New(nil)
	s.rememberName(workerThread, "New")
	if s.applyNames(map[string]string{workerThread: "Old"}, map[string]string{workerThread: "Other"}) {
		t.Fatal("stale read overwrote a confirmed rename")
	}
}

func nameServer(t *testing.T) *Server {
	t.Helper()
	s := New(func(ctx context.Context, c contract.Command) (contract.Result, error) {
		if c.Op == "renameSession" {
			if c.Actor != "user" || c.Fields["sessionId"] != workerThread || c.Fields["name"] != "Новое имя" {
				t.Fatal("incorrect rename target")
			}
			return contract.Result{}, nil
		}
		r, _ := data(ctx, c)
		rows(r["sessions"])[0]["sessionId"] = workerThread
		rows(r["questions"])[0]["owner"] = workerThread
		rows(r["assignments"])[0]["workerId"] = workerThread
		return r, nil
	})
	s.CanRename = true
	s.SyncNames = true
	return s
}

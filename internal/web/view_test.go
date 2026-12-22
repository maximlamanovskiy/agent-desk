package web

import (
	"agent-desk/internal/contract"
	"context"
	"strings"
	"testing"
)

func data(_ context.Context, c contract.Command) (contract.Result, error) {
	session := map[string]any{"name": "worker", "sessionId": "a", "state": "connected", "role": "independent"}
	a := map[string]any{"assignmentId": "t", "stage": "working", "due": "2026-01-01T10:00:00Z", "created": "2026-01-01T10:00:00Z", "history": []map[string]any{}}
	q := map[string]any{"chatCandidate": "linked", "chatText": "A", "title": "<script>", "owner": "a", "status": "open", "waiting": "user", "questionId": "q", "topicId": "t", "revision": 2, "draftRevision": 1234567890123456789, "draft": "my draft", "impact": "decision", "options": []string{"A", "B"}, "recommended": "A"}
	return contract.Result{"sessions": []map[string]any{session}, "assignments": []map[string]any{a}, "questions": []map[string]any{q}, "dbBytes": 15, "count": 3, "bytes": 5}, nil
}
func TestViews(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ path, want string }{
		{"sessions", "Connected"},
		{"questions", "1234567890123456789"},
		{"history", "Confirm chat answer"},
		{"assignments", "In progress"},
		{"settings", "15 B"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			t.Parallel()
			b := loginBrowser(t, New(data))
			w := b.send("/v1/view/"+tc.path, nil)
			html := w.Body.String()
			if w.Code != 200 || !strings.Contains(html, tc.want) || strings.Contains(html, "<script>") {
				t.Fatal(w.Code, html)
			}
		})
	}
}

func TestOperationResult(t *testing.T) {
	t.Parallel()
	b := loginBrowser(t, New(func(_ context.Context, c contract.Command) (contract.Result, error) {
		return contract.Result{"status": "pending", "operationId": c.Fields["operationId"]}, nil
	}))
	w := b.send("/v1/operations/a", nil)
	if w.Code != 202 || !strings.Contains(w.Body.String(), `data-operation="a"`) {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestQuestionViews(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, section    string
		filter           map[string]string
		status, archived string
	}{
		{"inbox", "questions", map[string]string{}, "open", "false"},
		{"session", "questions", map[string]string{"sessionId": "a", "archived": "true"}, "open", "false"},
		{"archive", "history", map[string]string{"archived": "true"}, "", "true"},
		{"resolved", "history", map[string]string{}, "resolved", "false"},
		{"direct", "questions", map[string]string{"questionId": "q"}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cmd := sectionCommand(tc.section, tc.filter)
			if cmd.Fields["status"] != tc.status || cmd.Fields["archived"] != tc.archived {
				t.Fatal(cmd.Fields)
			}
		})
	}
}

func TestDisconnectedDispatcherHeader(t *testing.T) {
	t.Parallel()
	b := loginBrowser(t, New(func(ctx context.Context, c contract.Command) (contract.Result, error) {
		result, e := data(ctx, c)
		result["externalGroups"] = []map[string]any{{"id": "d", "name": "Thread", "offline": true}}
		result["sessions"] = []map[string]any{{"owner": "d", "sessionId": "w", "name": "Worker", "role": "worker", "state": "working"}}
		return result, e
	}))
	w := b.send("/v1/view/sessions", nil)
	html := w.Body.String()
	if w.Code != 200 || !strings.Contains(html, "Dispatcher offline · Thread") || !strings.Contains(html, `data-id="w"`) || strings.Contains(html, `data-id="d"`) {
		t.Fatal("unexpected session group", w.Code)
	}
}

func TestSessionLaunchOptions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, query, want, absent string }{
		{"no target", "?host=window", "Desktop", "Window"},
		{"unknown host", "?host=unknown&target=a", "Desktop", "Window"},
		{"target", "?host=window&target=a%26b", `data-target="a&amp;b" selected`, `value="desktop" data-target`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := loginBrowser(t, New(func(ctx context.Context, c contract.Command) (contract.Result, error) {
				if c.Fields["host"] != "" || c.Fields["target"] != "" {
					t.Fatal("panel context reached domain query")
				}
				result, err := data(ctx, c)
				result["hosts"] = []map[string]any{{"id": "window", "label": "Window", "needsTarget": true}, {"id": "desktop", "label": "Desktop", "needsTarget": false}}
				return result, err
			}))
			w := b.send("/v1/view/sessions"+tc.query, nil)
			html := w.Body.String()
			if w.Code != 200 || !strings.Contains(html, tc.want) || strings.Contains(html, tc.absent) {
				t.Fatal(w.Code, html)
			}
		})
	}
}

func TestQuestionActionsWithoutDraft(t *testing.T) {
	t.Parallel()
	b := loginBrowser(t, New(func(ctx context.Context, c contract.Command) (contract.Result, error) {
		page, err := data(ctx, c)
		row := page["questions"].([]map[string]any)[0]
		row["draft"] = ""
		row["chatText"] = ""
		return page, err
	}))
	html := b.send("/v1/view/questions", nil).Body.String()
	_, compose, _ := strings.Cut(html, `<form hx-post="/v1/actions/answer" class="compose" id="answer-q">`)
	compose, _, _ = strings.Cut(compose, "</form>")
	if !strings.Contains(compose, `<textarea id="draft-q"`) || !strings.Contains(html, `form="answer-q" class="primary">Send</button>`) || !strings.Contains(html, `hx-include="#draft-q"`) {
		t.Fatal("missing send or save action for current input")
	}
	if !strings.Contains(html, `hx-post="/v1/actions/dismissQuestion"`) || !strings.Contains(html, ">No longer relevant</button>") {
		t.Fatal("missing question dismissal")
	}
	if !strings.Contains(html, `name="chatCandidate" value="linked"`) || !strings.Contains(html, "Paste the original") {
		t.Fatal("missing separate confirmation field")
	}
}

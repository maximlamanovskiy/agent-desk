package web

import (
	"agent-desk/internal/contract"
	"context"
	"fmt"
	"math/rand/v2"
	"net/url"
	"strings"
	"testing"
)

func TestResourceClaims(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ lang, idle, queue, edit string }{
		{"en", "Prolonged inactivity", "Queue", "Save limit"},
		{"ru", "Долгий простой", "Очередь", "Сохранить лимит"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			t.Parallel()
			s := New(resourceData)
			s.Language = func(context.Context) (string, error) { return tc.lang, nil }
			response := loginBrowser(t, s).send("/v1/view/resources", nil)
			body := response.Body.String()
			for _, want := range []string{tc.idle, tc.queue, tc.edit, "worker", "01:01:01", "Проверка &lt;1&gt;", "1 / 1", "Build", "waiter-b", "waiter-a"} {
				if !strings.Contains(body, want) {
					t.Errorf("missing %q in %s", want, body)
				}
			}
			if strings.Contains(body, "/deleteResource") || strings.Contains(body, "/release") || strings.Index(body, "waiter-b") >= strings.Index(body, "waiter-a") {
				t.Fatal(body)
			}
		})
	}
}

func resourceData(ctx context.Context, c contract.Command) (contract.Result, error) {
	if c.Op == "sessions" {
		return data(ctx, c)
	}
	if c.Op != "resources" || c.Actor != "user" {
		return nil, contract.Fail("forbidden")
	}
	claims := []map[string]any{
		{"owner": "a", "kind": "manual", "idle": true, "reason": "Проверка <1>", "seconds": int64(3661)},
		{"owner": "waiter-b", "kind": "wait", "seconds": int64(3)},
		{"owner": "waiter-a", "kind": "wait", "seconds": int64(2)},
	}
	return contract.Result{"resources": []map[string]any{{"name": "build", "description": "Build", "used": 1, "limit": 1, "claims": claims}}}, nil
}

func TestResourceActions(t *testing.T) {
	t.Parallel()
	b, closePanel := openPanel(t, t.TempDir())
	defer closePanel()
	form := url.Values{"name": {"tests"}, "limit": {"2"}, "description": {"Tests"}}
	b.resourceAction(t, form, "createResource", 200)
	page := b.send("/v1/view/resources", nil).Body.String()
	form.Del("description")
	b.resourceAction(t, form, "setResourceLimit", 400)
	form.Set("limit", "3")
	form.Set("expectedRevision", resourceRevision(t, page, "setResourceLimit"))
	b.resourceAction(t, form, "setResourceLimit", 200)
	page = b.send("/v1/view/resources", nil).Body.String()
	if !strings.Contains(page, "0 / 3") {
		t.Fatal(page)
	}
	form.Set("limit", "4")
	b.resourceAction(t, form, "setResourceLimit", 409)
	form.Del("limit")
	form.Set("expectedRevision", resourceRevision(t, page, "deleteResource"))
	b.resourceAction(t, form, "deleteResource", 200)
	if page := b.send("/v1/view/resources", nil).Body.String(); !strings.Contains(page, "No resources yet.") {
		t.Fatal(page)
	}
	b.resourceAction(t, url.Values{"name": {"tests"}, "limit": {"3"}, "description": {"Tests"}}, "createResource", 200)
	b.resourceAction(t, form, "deleteResource", 409)
}

func resourceRevision(t *testing.T, page, action string) string {
	t.Helper()
	_, tail, ok := strings.Cut(page, `hx-post="/v1/actions/`+action+`"`)
	if !ok {
		t.Fatal(action, page)
	}
	form, _, _ := strings.Cut(tail, "</form>")
	_, tail, ok = strings.Cut(form, `name="expectedRevision" value="`)
	if !ok {
		t.Fatal(action, form)
	}
	revision, _, _ := strings.Cut(tail, `"`)
	return revision
}

func (b browser) resourceAction(t *testing.T, form url.Values, action string, code int) {
	t.Helper()
	form.Set("requestId", fmt.Sprintf("37f8da88-6257-45f9-8ee4-%012x", rand.Uint64()>>16))
	w := b.send("/v1/actions/"+action, form)
	if w.Code != code || (code == 409 && !strings.Contains(w.Body.String(), "stale_revision")) {
		t.Fatal(action, w.Code, w.Body.String())
	}
}

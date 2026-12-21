package web

import (
	"agent-desk/internal/contract"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const origin = "http://127.0.0.1:42019"
const requestID = "09c0fbb3-e121-4676-b78e-0bde394a0502"

type browser struct {
	server   *Server
	token    string
	cookie   *http.Cookie
	language string
}

func (b browser) send(path string, fields url.Values) *httptest.ResponseRecorder {
	method := "GET"
	if fields != nil {
		method = "POST"
	}
	r := httptest.NewRequest(method, origin+path, strings.NewReader(fields.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", origin)
	if b.cookie != nil {
		r.AddCookie(b.cookie)
	}
	if b.language != "" {
		r.AddCookie(&http.Cookie{Name: "agent_desk_language", Value: b.language})
	}
	r.Header.Set("X-CSRF-Token", b.token)
	w := httptest.NewRecorder()
	b.server.ServeHTTP(w, r)
	return w
}
func loginBrowser(t *testing.T, s *Server) browser {
	t.Helper()
	b := browser{server: s}
	w := b.send("/v1/session", url.Values{"code": {s.Ticket()}})
	if w.Code != 204 {
		t.Fatal(w.Code)
	}
	b.token = w.Header().Get("X-CSRF-Token")
	b.cookie = w.Result().Cookies()[0]
	return b
}
func TestTicket(t *testing.T) {
	t.Parallel()
	s := New(nil)
	b := browser{server: s}
	fields := url.Values{"code": {s.Ticket()}}
	w := b.send("/v1/session", fields)
	if w.Code != 204 {
		t.Fatal(w.Code)
	}
	c := w.Result().Cookies()[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatal("missing cookie protections")
	}
	if b.send("/v1/session", fields).Code != 401 {
		t.Fatal("ticket replay")
	}
	if b.send("/v1/view/questions", nil).Code != 401 {
		t.Fatal("missing session accepted")
	}
}
func TestDenied(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, host, from string
		csrf             bool
	}{
		{"host", "other:42019", origin, true},
		{"origin", "127.0.0.1:42019", "https://other.invalid", true},
		{"csrf", "127.0.0.1:42019", origin, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := loginBrowser(t, New(nil))
			r := httptest.NewRequest("POST", origin+"/v1/actions/answer", nil)
			r.Host = tc.host
			r.AddCookie(b.cookie)
			r.Header.Set("Origin", tc.from)
			if tc.csrf {
				r.Header.Set("X-CSRF-Token", b.token)
			}
			w := httptest.NewRecorder()
			b.server.ServeHTTP(w, r)
			if w.Code != 403 {
				t.Fatal(w.Code)
			}
		})
	}
}
func TestUserCommand(t *testing.T) {
	t.Parallel()
	b := loginBrowser(t, New(func(_ context.Context, c contract.Command) (contract.Result, error) {
		if c.Actor != "user" || c.Op != "draft" || c.Key != requestID || c.Fields["text"] != "variant" {
			t.Fatal("wrong draft command")
		}
		return contract.Result{"revision": 1}, nil
	}))
	f := url.Values{"requestId": {requestID}, "text": {"variant"}, "questionId": {"q"}, "expectedRevision": {"1"}, "draftRevision": {"0"}}
	if w := b.send("/v1/actions/draft", f); w.Code != 200 || !strings.Contains(w.Body.String(), "Draft saved") {
		t.Fatal(w.Code)
	}
}
func TestProtectedCommand(t *testing.T) {
	t.Parallel()
	b := loginBrowser(t, New(nil))
	f := url.Values{"requestId": {requestID}}
	if b.send("/v1/actions/report", f).Code != 403 {
		t.Fatal("agent-only operation")
	}
	f.Set("text", "password=fake-test")
	if b.send("/v1/actions/draft", f).Code != 400 {
		t.Fatal("protected data crossed boundary")
	}
}

func TestEventReset(t *testing.T) {
	t.Parallel()
	s := New(nil)
	b := loginBrowser(t, s)
	s.Refresh()
	s.Refresh()
	ctx, cancel := context.WithCancel(t.Context())
	req := httptest.NewRequestWithContext(ctx, "GET", origin+"/v1/events", nil)
	req.AddCookie(b.cookie)
	req.Header.Set("Last-Event-ID", "1")
	w := httptest.NewRecorder()
	cancel()
	s.ServeHTTP(w, req)
	if w.Body.String() != "id: 3\nevent: reset\ndata: {\"section\":\"all\",\"version\":3}\n\n" {
		t.Fatal("missing reset")
	}
}

func TestMultipleWindows(t *testing.T) {
	t.Parallel()
	b := loginBrowser(t, New(nil))
	w := b.send("/v1/session", url.Values{"code": {b.server.Ticket()}})
	if len(w.Result().Cookies()) != 0 || w.Header().Get("X-CSRF-Token") != b.token {
		t.Fatal("second tab displaced first")
	}
}

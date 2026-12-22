package web

import (
	"context"
	"crypto/rand"
	"embed"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"agent-desk/internal/contract"
)

//go:embed assets templates
var files embed.FS

type login struct {
	csrf  string
	until time.Time
}

type Server struct {
	Language             func(context.Context) (string, error)
	LocalNames           func(context.Context, []string) (map[string]string, error)
	CanRename, SyncNames bool
	names                nameCache
	call                 func(context.Context, contract.Command) (contract.Result, error)
	mux                  *http.ServeMux
	mu                   sync.Mutex
	codes                map[string]time.Time
	sessions             map[string]login
	cookie               string
	version              uint64
	changed              chan struct{}
}

func New(call func(context.Context, contract.Command) (contract.Result, error)) *Server {
	s := &Server{call: call, mux: http.NewServeMux(), codes: map[string]time.Time{}, sessions: map[string]login{}, cookie: "desk_" + rand.Text(), version: 1, changed: make(chan struct{})}
	s.names = nameCache{titles: map[string]string{}, pending: make(chan struct{}, 1)}
	s.mux.Handle("GET /assets/", http.FileServerFS(files))
	s.mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { render(w, "index", nil) })
	s.mux.HandleFunc("POST /v1/session", s.exchange)
	s.mux.HandleFunc("GET /v1/view/{section}", s.view)
	s.mux.HandleFunc("GET /v1/events", s.events)
	s.mux.HandleFunc("POST /v1/actions/{op}", s.action)
	s.mux.HandleFunc("GET /v1/operations/{id}", s.operation)
	return s
}

func local(r *http.Request) bool {
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil || host != "127.0.0.1" {
		return false
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return false
	}
	addr, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	return !ok || addr.String() == r.Host
}

func (s *Server) authenticate(r *http.Request) error {
	origin := r.Header.Get("Origin")
	if (r.Method == "POST" || origin != "") && origin != "http://"+r.Host {
		return contract.Fail("forbidden")
	}
	if r.URL.Path == "/v1/session" {
		return nil
	}
	return s.confirmSession(r)
}
func (s *Server) confirmSession(r *http.Request) error {
	cookie, err := r.Cookie(s.cookie)
	if err != nil {
		return contract.Fail("unauthenticated")
	}
	s.mu.Lock()
	session := s.sessions[cookie.Value]
	s.mu.Unlock()
	if time.Now().After(session.until) {
		return contract.Fail("unauthenticated")
	}
	if r.Method == "POST" && r.Header.Get("X-CSRF-Token") != session.csrf {
		return contract.Fail("forbidden")
	}
	return nil
}

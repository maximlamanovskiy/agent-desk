package web

import (
	"agent-desk/internal/contract"
	"crypto/rand"
	"net/http"
	"time"
)

func (s *Server) Ticket() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, end := range s.codes {
		if now.After(end) {
			delete(s.codes, k)
		}
	}
	for k, entry := range s.sessions {
		if now.After(entry.until) {
			delete(s.sessions, k)
		}
	}
	code := rand.Text()
	s.codes[code] = now.Add(time.Minute)
	return code
}

func (s *Server) exchange(w http.ResponseWriter, r *http.Request) {
	code := r.PostFormValue("code")
	s.mu.Lock()
	defer s.mu.Unlock()
	if code != "" && time.Now().Before(s.codes[code]) {
		delete(s.codes, code)
		if s.resume(w, r) {
			return
		}
		id := rand.Text()
		s.sessions[id] = login{csrf: rand.Text(), until: time.Now().Add(12 * time.Hour)}
		http.SetCookie(w, &http.Cookie{Name: s.cookie, Value: id, HttpOnly: true, Path: "/", SameSite: http.SameSiteStrictMode})
		w.Header().Set("X-CSRF-Token", s.sessions[id].csrf)
		w.WriteHeader(204)
		return
	}
	if code == "" && s.resume(w, r) {
		return
	}
	failure(w, contract.Fail("unauthenticated"), "")
}

func (s *Server) resume(w http.ResponseWriter, r *http.Request) bool {
	c, err := r.Cookie(s.cookie)
	if err != nil || time.Now().After(s.sessions[c.Value].until) {
		return false
	}
	w.Header().Set("X-CSRF-Token", s.sessions[c.Value].csrf)
	w.WriteHeader(204)
	return true
}

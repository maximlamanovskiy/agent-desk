package web

import (
	"agent-desk/internal/contract"
	"context"
	"net/http"
	"strings"
	"time"
)

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Language", "en")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'self'")
	w.Header().Set("Referrer-Policy", "same-origin")
	if !local(r) {
		failure(w, contract.Fail("forbidden"), "")
		return
	}
	if r.URL.Path != "/" && !strings.HasPrefix(r.URL.Path, "/assets/") {
		if err := s.authenticate(r); err != nil {
			failure(w, err, "")
			return
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	if r.URL.Path != "/v1/events" {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		r = r.WithContext(ctx)
	}
	if err := s.applyLanguage(w, r); err != nil {
		failure(w, err, "")
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) applyLanguage(w http.ResponseWriter, r *http.Request) error {
	if s.Language == nil || strings.HasPrefix(r.URL.Path, "/assets/") || r.URL.Path == "/v1/events" {
		return nil
	}
	lang, err := s.Language(r.Context())
	if err != nil {
		return err
	}
	if lang == "ru" {
		w.Header().Set("Content-Language", lang)
	}
	return nil
}

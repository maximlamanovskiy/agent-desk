package web

import (
	"fmt"
	"net/http"
	"strconv"
	"time"
)

func (s *Server) Refresh() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.version++
	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *Server) snapshot() (uint64, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.version, s.changed
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.names.viewers++
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.names.viewers--; s.mu.Unlock() }()
	w.Header().Set("Content-Type", "text/event-stream")
	controller := http.NewResponseController(w)
	last, _ := strconv.ParseUint(r.Header.Get("Last-Event-ID"), 10, 64)
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		current, changed := s.snapshot()
		if !signal(w, controller, last, current) {
			return
		}
		last = current
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			if s.authenticate(r) != nil {
				return
			}
		case <-changed:
		}
	}
}

func signal(w http.ResponseWriter, ctrl *http.ResponseController, last, current uint64) bool {
	_ = ctrl.SetWriteDeadline(time.Now().Add(10 * time.Second))
	event := "refresh"
	if last+1 != current {
		event = "reset"
	}
	frame := ": heartbeat\n\n"
	if last != current {
		frame = fmt.Sprintf("id: %d\nevent: %s\ndata: {\"section\":\"all\",\"version\":%d}\n\n", current, event, current)
	}
	_, err := w.Write([]byte(frame))
	return err == nil && ctrl.Flush() == nil
}

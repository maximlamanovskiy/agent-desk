package web

import (
	"agent-desk/internal/contract"
	"context"
	"maps"
	"slices"
	"time"
)

type nameCache struct {
	titles  map[string]string
	pending chan struct{}
	viewers int
}

func (s *Server) WatchNames(ctx context.Context, read func(context.Context, []string) (map[string]string, error)) {
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.names.pending:
		case <-tick.C:
			if !s.keepNames() {
				continue
			}
		}
		before := s.snapshotNames()
		titles, err := read(ctx, slices.Collect(maps.Keys(before)))
		if err == nil && s.applyNames(before, titles) {
			s.Refresh()
		}
	}
}

func (s *Server) snapshotNames() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.names.titles)
}

func (s *Server) keepNames() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.names.viewers == 0 {
		clear(s.names.titles)
		return false
	}
	return true
}

func (s *Server) applyNames(before, titles map[string]string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for id, old := range before {
		name, found := titles[id]
		if found && name != old && s.names.titles[id] == old && !contract.Sensitive(name) {
			s.names.titles[id] = name
			changed = true
		}
	}
	return changed
}

func (s *Server) rememberName(id, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.names.titles[id] = name
}

func (s *Server) populateNames(ctx context.Context, page contract.Result) error {
	names := pageNames(page)
	if s.LocalNames != nil {
		local, err := s.LocalNames(ctx, slices.Collect(maps.Keys(names)))
		if err != nil {
			return err
		}
		maps.Copy(names, local)
	}
	s.addTitles(names)
	page["names"] = names
	for _, claim := range resourceClaims(page) {
		owner, _ := claim["owner"].(string)
		claim["title"] = names[owner]
	}
	for _, row := range rows(page["sessions"]) {
		id, _ := row["sessionId"].(string)
		row["name"] = names[id]
		row["canRename"] = s.CanRename && uuid.MatchString(id)
	}
	return nil
}

func (s *Server) addTitles(names map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id := range names {
		if !uuid.MatchString(id) {
			continue
		}
		title, known := s.names.titles[id]
		if title != "" {
			names[id] = title
		}
		if !known && s.SyncNames {
			s.names.titles[id] = ""
			select {
			case s.names.pending <- struct{}{}:
			default:
			}
		}
	}
}

func rows(v any) []map[string]any {
	items, _ := v.([]map[string]any)
	return items
}

func resourceClaims(page contract.Result) []map[string]any {
	var claims []map[string]any
	for _, resource := range rows(page["resources"]) {
		claims = append(claims, rows(resource["claims"])...)
	}
	return claims
}

func pageNames(page contract.Result) map[string]string {
	names := threadLabels{}
	for _, claim := range resourceClaims(page) {
		names.add(claim["owner"], nil)
	}

	ids, _ := page["dispatchers"].([]string)
	for _, id := range ids {
		names.add(id, nil)
	}
	for _, key := range []string{"sessions", "externalGroups", "questions", "pinRequests", "deliveries", "launches", "assignments"} {
		for _, row := range rows(page[key]) {
			names.add(row["sessionId"], row["name"])
			names.add(row["id"], row["name"])
			names.add(row["workerId"], row["workerName"])
			for _, field := range []string{"dispatcherId", "owner", "threadId", "actor"} {
				names.add(row[field], nil)
			}
			members, _ := row["sessionIds"].([]string)
			for _, id := range members {
				names.add(id, nil)
			}
			for _, report := range rows(row["history"]) {
				names.add(report["actor"], nil)
			}
		}
	}
	return names
}

type threadLabels map[string]string

func (names threadLabels) add(value, defaultName any) {
	id, _ := value.(string)
	if id == "" {
		return
	}
	name, _ := defaultName.(string)
	if name != "" && name != id {
		names[id] = name
		return
	}
	if names[id] != "" {
		return
	}
	names[id] = id
	if uuid.MatchString(id) {
		names[id] = id[len(id)-8:]
	}
}

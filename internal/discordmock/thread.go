package discordmock

import (
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"
)

func (s *Server) activeThreads(w http.ResponseWriter, guildID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []any{}
	for _, channel := range s.channels {
		if channel.guildID == guildID && channel.thread != nil && !channel.thread.archived {
			out = append(out, channel.json())
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"threads": out, "members": []any{}})
}

// archivedThreads lists archived threads, most recently archived first, the way Discord does.
func (s *Server) archivedThreads(w http.ResponseWriter, parentID string, private bool, query url.Values) {
	limit := 50
	if parsed, err := strconv.Atoi(query.Get("limit")); err == nil && parsed > 0 {
		limit = parsed
	}
	before, beforeErr := time.Parse(time.RFC3339, query.Get("before"))
	s.mu.Lock()
	defer s.mu.Unlock()
	found := []*channelState{}
	for _, channel := range s.channels {
		if channel.parentID != parentID || channel.thread == nil || !channel.thread.archived || (channel.kind == 12) != private {
			continue
		}
		if beforeErr == nil && !channel.thread.changed.Before(before) {
			continue
		}
		found = append(found, channel)
	}
	sort.Slice(found, func(i, j int) bool { return found[i].thread.changed.After(found[j].thread.changed) })
	more := len(found) > limit
	if more {
		found = found[:limit]
	}
	out := []any{}
	for _, channel := range found {
		out = append(out, channel.json())
	}
	writeJSON(w, http.StatusOK, map[string]any{"threads": out, "members": []any{}, "has_more": more})
}

// patchThread applies archived and locked. An archived thread refuses edits that do not open it.
// The caller holds s.mu.
func patchThread(w http.ResponseWriter, r *http.Request, channel *channelState) {
	var body struct {
		Archived *bool `json:"archived"`
		Locked   *bool `json:"locked"`
	}
	_ = readJSON(r, &body)
	thread := channel.thread
	if thread.archived && (body.Archived == nil || *body.Archived) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"message": "Thread is archived", "code": 50083})
		return
	}
	if body.Archived != nil && *body.Archived != thread.archived {
		thread.archived = *body.Archived
		thread.changed = time.Now().UTC()
	}
	if body.Locked != nil {
		thread.locked = *body.Locked
	}
	writeJSON(w, http.StatusOK, channel.json())
}

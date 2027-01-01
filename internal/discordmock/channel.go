package discordmock

import (
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (s *Server) channelRoute(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 0 {
		s.miss(w, r)
		return
	}
	channelID := parts[0]
	if len(parts) == 1 {
		s.oneChannel(w, r, channelID)
		return
	}
	if len(parts) == 4 && parts[1] == "threads" && parts[2] == "archived" && r.Method == http.MethodGet {
		if s.rejectChannel(w, channelID) {
			return
		}
		s.archivedThreads(w, channelID, parts[3] == "private", r.URL.Query())
		return
	}
	if len(parts) == 3 && parts[1] == "permissions" {
		s.channelPermission(w, r, channelID, parts[2])
		return
	}
	if parts[1] != "messages" {
		s.miss(w, r)
		return
	}
	if len(parts) == 2 && r.Method == http.MethodGet {
		if s.rejectChannel(w, channelID) {
			return
		}
		writeJSON(w, http.StatusOK, s.channelMessages(channelID, r.URL.Query()))
		return
	}
	if len(parts) == 2 && r.Method == http.MethodPost {
		if s.rejectChannel(w, channelID) {
			return
		}
		s.createMessage(w, r, channelID)
		return
	}
	if len(parts) == 3 && parts[2] == "bulk-delete" && r.Method == http.MethodPost {
		if s.rejectChannel(w, channelID) {
			return
		}
		s.bulkDelete(w, r, channelID)
		return
	}
	if len(parts) < 3 {
		s.miss(w, r)
		return
	}
	messageID := parts[2]
	if len(parts) == 3 {
		s.oneMessage(w, r, channelID, messageID)
		return
	}
	if parts[3] == "reactions" {
		s.mu.Lock()
		item, ok := s.messages[messageID]
		if ok && r.Method == http.MethodDelete && len(parts) == 6 && parts[5] != "@me" {
			item.removedReactions = append(item.removedReactions, parts[4]+"|"+parts[5])
		}
		if ok && len(parts) == 6 && parts[5] == "@me" {
			if item.reactions == nil {
				item.reactions = map[string]int{}
			}
			if r.Method == http.MethodPut {
				item.reactions[parts[4]] = 0
			} else {
				delete(item.reactions, parts[4])
			}
		}
		s.mu.Unlock()
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"message": "Unknown Message", "code": 10008})
			return
		}
		writeJSON(w, http.StatusNoContent, nil)
		return
	}
	s.miss(w, r)
}

func (s *Server) oneChannel(w http.ResponseWriter, r *http.Request, channelID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	channel := s.channels[channelID]
	if channel == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Unknown Channel", "code": 10003})
		return
	}
	if parent := s.channels[channel.parentID]; channel.thread != nil && r.Method != http.MethodGet && parent != nil && parent.forbidden {
		writeJSON(w, http.StatusForbidden, map[string]any{"message": "Missing Permissions", "code": 50013})
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, channel.json())
	case http.MethodPatch:
		if channel.thread != nil {
			patchThread(w, r, channel)
			return
		}
		if channel.editStatus >= 400 && channel.editStatus < 500 {
			writeJSON(w, channel.editStatus, map[string]any{"message": "Missing Permissions", "code": 50013})
			return
		}
		var body struct {
			Name             string          `json:"name"`
			ParentID         json.RawMessage `json:"parent_id"`
			RateLimitPerUser *int            `json:"rate_limit_per_user"`
			Overwrites       *[]struct {
				ID    string      `json:"id"`
				Type  int         `json:"type"`
				Allow json.Number `json:"allow"`
				Deny  json.Number `json:"deny"`
			} `json:"permission_overwrites"`
		}
		if readJSON(r, &body) {
			if body.Name != "" {
				channel.name = body.Name
			}
			if body.ParentID != nil {
				var parentID string
				_ = json.Unmarshal(body.ParentID, &parentID)
				children := 0
				for _, other := range s.channels {
					if parentID != "" && other.parentID == parentID && other != channel {
						children++
					}
				}
				if children >= 50 {
					writeJSON(w, http.StatusBadRequest, map[string]any{"message": "Maximum number of channels in category reached (50)", "code": 30013})
					return
				}
				channel.parentID = parentID
			}
			if body.RateLimitPerUser != nil {
				channel.rateLimit = *body.RateLimitPerUser
			}
			if body.Overwrites != nil {
				overwrites := map[string]permBits{}
				for _, item := range *body.Overwrites {
					allow, _ := item.Allow.Int64()
					deny, _ := item.Deny.Int64()
					overwrites[item.ID] = permBits{member: item.Type == 1, allow: allow, deny: deny}
				}
				channel.overwrites = overwrites
			}
		}
		if channel.editStatus >= 500 {
			writeJSON(w, channel.editStatus, map[string]any{"message": "Internal Server Error"})
			return
		}
		writeJSON(w, http.StatusOK, channel.json())
	case http.MethodDelete:
		item := channel.json()
		delete(s.channels, channelID)
		writeJSON(w, http.StatusOK, item)
	default:
		s.miss(w, r)
	}
}

func (s *Server) channelPermission(w http.ResponseWriter, r *http.Request, channelID, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	channel := s.channels[channelID]
	if channel == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Unknown Channel", "code": 10003})
		return
	}
	if channel.editStatus >= 400 && channel.editStatus < 500 {
		writeJSON(w, channel.editStatus, map[string]any{"message": "Missing Permissions", "code": 50013})
		return
	}
	switch r.Method {
	case http.MethodPut:
		var body struct {
			Type  int         `json:"type"`
			Allow json.Number `json:"allow"`
			Deny  json.Number `json:"deny"`
		}
		if !readJSON(r, &body) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"message": "Invalid Form Body"})
			return
		}
		allow, _ := body.Allow.Int64()
		deny, _ := body.Deny.Int64()
		if channel.overwrites == nil {
			channel.overwrites = map[string]permBits{}
		}
		channel.overwrites[id] = permBits{member: body.Type == 1, allow: allow, deny: deny}
	case http.MethodDelete:
		if _, ok := channel.overwrites[id]; !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"message": "Unknown Overwrite", "code": 10009})
			return
		}
		delete(channel.overwrites, id)
	default:
		s.miss(w, r)
		return
	}
	if channel.editStatus >= 500 {
		writeJSON(w, channel.editStatus, map[string]any{"message": "Internal Server Error"})
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

func (s *Server) createMessage(w http.ResponseWriter, r *http.Request, channelID string) {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if strings.HasPrefix(mediaType, "multipart/") {
		s.createMultipartMessage(w, r, channelID)
		return
	}
	var body struct {
		Content         string `json:"content"`
		AllowedMentions *struct {
			Parse []string `json:"parse"`
			Users []string `json:"users"`
			Roles []string `json:"roles"`
		} `json:"allowed_mentions"`
		Embeds     []mockEmbed     `json:"embeds"`
		Components json.RawMessage `json:"components"`
	}
	if !readJSON(r, &body) {
		body.Content = ""
	}
	text := body.Content
	if text == "" {
		for _, embed := range body.Embeds {
			if embed.Title != "" {
				if text != "" {
					text += "\n"
				}
				text += embed.Title
			}
			if embed.Description != "" {
				if text != "" {
					text += "\n"
				}
				text += embed.Description
			}
		}
	}
	now := time.Now().UTC()
	id := s.messageID(now)
	var mentionUsers, mentionRoles, mentionParse []string
	if body.AllowedMentions != nil {
		mentionUsers = append([]string{}, body.AllowedMentions.Users...)
		mentionRoles = append([]string{}, body.AllowedMentions.Roles...)
		mentionParse = append([]string{}, body.AllowedMentions.Parse...)
	}
	s.mu.Lock()
	customIDs, labels := componentFields(body.Components)
	s.messages[id] = &messageState{
		id: id, channelID: channelID, authorID: s.botIn(channelID), bot: true, content: text, timestamp: now,
		mentionUsers: mentionUsers, mentionRoles: mentionRoles, mentionParse: mentionParse, customIDs: customIDs, labels: labels,
		embeds: body.Embeds,
	}
	item := s.messages[id].json()
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) createMultipartMessage(w http.ResponseWriter, r *http.Request, channelID string) {
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"message": "Invalid Form Body"})
		return
	}
	reader := multipart.NewReader(r.Body, params["boundary"])
	text := ""
	var components json.RawMessage
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		body, _ := io.ReadAll(part)
		switch part.FormName() {
		case "payload_json":
			var payload struct {
				Content    string          `json:"content"`
				Components json.RawMessage `json:"components"`
			}
			if json.Unmarshal(body, &payload) == nil {
				text = payload.Content
				components = payload.Components
			}
		default:
			if len(body) > 0 {
				if text != "" {
					text += "\n"
				}
				text += string(body)
			}
		}
	}
	now := time.Now().UTC()
	id := s.messageID(now)
	customIDs, labels := componentFields(components)
	s.mu.Lock()
	s.messages[id] = &messageState{
		id: id, channelID: channelID, authorID: s.botIn(channelID), bot: true, content: text, timestamp: now,
		customIDs: customIDs, labels: labels,
	}
	item := s.messages[id].json()
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) oneMessage(w http.ResponseWriter, r *http.Request, channelID, messageID string) {
	if r.Method == http.MethodDelete && s.rejectChannel(w, channelID) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	item := s.messages[messageID]
	if item == nil || item.channelID != channelID {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Unknown Message", "code": 10008})
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, item.json())
	case http.MethodPatch:
		var body struct {
			Content    *string         `json:"content"`
			Embeds     []mockEmbed     `json:"embeds"`
			Components json.RawMessage `json:"components"`
		}
		if readJSON(r, &body) && body.Embeds != nil {
			item.embeds = body.Embeds
		}
		if body.Content != nil {
			item.content = *body.Content
			if item.content == "" {
				for _, embed := range body.Embeds {
					item.content = strings.TrimSpace(strings.Join([]string{item.content, embed.Title, embed.Description}, "\n"))
				}
			}
		}
		if len(body.Components) > 0 {
			item.customIDs, item.labels = componentFields(body.Components)
		}
		writeJSON(w, http.StatusOK, item.json())
	case http.MethodDelete:
		delete(s.messages, messageID)
		writeJSON(w, http.StatusNoContent, nil)
	default:
		s.miss(w, r)
	}
}

func (s *Server) bulkDelete(w http.ResponseWriter, r *http.Request, channelID string) {
	var body struct {
		Messages []string `json:"messages"`
	}
	_ = readJSON(r, &body)
	cutoff := time.Now().Add(-14 * 24 * time.Hour)
	s.mu.Lock()
	tooOld := false
	for _, id := range body.Messages {
		item := s.messages[id]
		if item != nil && item.channelID == channelID && item.timestamp.Before(cutoff) {
			tooOld = true
			break
		}
	}
	if !tooOld {
		for _, id := range body.Messages {
			item := s.messages[id]
			if item != nil && item.channelID == channelID {
				delete(s.messages, id)
			}
		}
	}
	s.mu.Unlock()
	if tooOld {
		writeJSON(w, http.StatusBadRequest, map[string]any{"message": "A message provided was too old to bulk delete.", "code": 50034})
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

func (s *Server) rejectChannel(w http.ResponseWriter, channelID string) bool {
	s.mu.Lock()
	channel := s.channels[channelID]
	missing := channel == nil
	forbidden := channel != nil && channel.forbidden
	s.mu.Unlock()
	if missing {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Unknown Channel", "code": 10003})
		return true
	}
	if forbidden {
		writeJSON(w, http.StatusForbidden, map[string]any{"message": "Missing Permissions", "code": 50013})
		return true
	}
	return false
}

func (s *Server) channelMessages(channelID string, query url.Values) []any {
	limit := 50
	if raw := query.Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	if limit > 100 {
		limit = 100
	}
	before := query.Get("before")
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]*messageState, 0)
	for _, item := range s.messages {
		if item.channelID != channelID {
			continue
		}
		if before != "" && !snowflakeLess(item.id, before) {
			continue
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return snowflakeLess(items[j].id, items[i].id) })
	if len(items) > limit {
		items = items[:limit]
	}
	out := make([]any, 0, len(items))
	for _, item := range items {
		out = append(out, item.json())
	}
	return out
}

func (s *Server) messageCopies(channelID string) []Message {
	items := make([]*messageState, 0)
	for _, item := range s.messages {
		if item.channelID == channelID {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].id > items[j].id })
	out := make([]Message, 0, len(items))
	for _, item := range items {
		out = append(out, Message{
			ID: item.id, ChannelID: item.channelID, AuthorID: item.authorID, Content: item.content,
			MentionUsers: append([]string{}, item.mentionUsers...), MentionRoles: append([]string{}, item.mentionRoles...), MentionParse: append([]string{}, item.mentionParse...),
			CustomIDs: append([]string{}, item.customIDs...), Labels: append([]string{}, item.labels...),
			RemovedReactions: append([]string{}, item.removedReactions...),
		})
	}
	return out
}

func (s *Server) userRoute(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 2 && parts[0] == "@me" && parts[1] == "channels" && r.Method == http.MethodPost {
		var body struct {
			RecipientID string `json:"recipient_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		id := s.allocID()
		s.mu.Lock()
		s.channels[id] = &channelState{id: id, name: "dm", kind: 1, recipient: body.RecipientID}
		item := s.channels[id].json()
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, item)
		return
	}
	s.miss(w, r)
}

func componentFields(raw json.RawMessage) ([]string, []string) {
	if len(raw) == 0 {
		return nil, nil
	}
	var data any
	if json.Unmarshal(raw, &data) != nil {
		return nil, nil
	}
	var ids, labels []string
	collectCustomIDs(data, &ids)
	collectLabels(data, &labels)
	return ids, labels
}

func collectLabels(value any, labels *[]string) {
	switch item := value.(type) {
	case map[string]any:
		if label, ok := item["label"].(string); ok && label != "" {
			*labels = append(*labels, label)
		}
		for _, child := range item {
			collectLabels(child, labels)
		}
	case []any:
		for _, child := range item {
			collectLabels(child, labels)
		}
	}
}

// botIn returns the bot's id in the channel's server. The caller holds the lock.
func (s *Server) botIn(channelID string) string {
	channel := s.channels[channelID]
	if channel == nil || s.guilds[channel.guildID] == nil {
		return ""
	}
	for _, member := range s.guilds[channel.guildID].members {
		if member.bot {
			return member.id
		}
	}
	return ""
}

func (c *channelState) json() map[string]any {
	overwrites := []any{}
	for id, bits := range c.overwrites {
		kind := 0
		if bits.member {
			kind = 1
		}
		overwrites = append(overwrites, map[string]any{
			"id": id, "type": kind, "allow": strconv.FormatInt(bits.allow, 10), "deny": strconv.FormatInt(bits.deny, 10),
		})
	}
	out := map[string]any{
		"permission_overwrites": overwrites,
		"id":                    c.id, "guild_id": c.guildID, "name": c.name, "type": c.kind,
		"parent_id": c.parentID, "rate_limit_per_user": c.rateLimit,
	}
	if c.thread != nil {
		out["last_message_id"] = c.thread.lastMessageID
		out["thread_metadata"] = map[string]any{
			"archived": c.thread.archived, "locked": c.thread.locked,
			"archive_timestamp": c.thread.changed.Format(time.RFC3339Nano), "auto_archive_duration": 1440,
		}
		if c.thread.pinned {
			out["flags"] = 1 << 1
		}
	}
	return out
}

func snowflakeLess(a, b string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// mockEmbed keeps the embed parts the bot reads back.
type mockEmbed struct {
	Title       string           `json:"title,omitempty"`
	Description string           `json:"description,omitempty"`
	Color       int              `json:"color,omitempty"`
	Fields      []mockEmbedField `json:"fields,omitempty"`
}

type mockEmbedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline,omitempty"`
}

func (m *messageState) json() map[string]any {
	out := map[string]any{
		"id": m.id, "channel_id": m.channelID, "content": m.content,
		"timestamp": m.timestamp.Format(time.RFC3339Nano),
		"pinned":    m.pinned,
		"author": map[string]any{
			"id": m.authorID, "username": "member", "bot": m.bot,
		},
	}
	if len(m.embeds) > 0 {
		out["embeds"] = m.embeds
	}
	if len(m.labels) > 0 {
		buttons := []any{}
		for _, label := range m.labels {
			buttons = append(buttons, map[string]any{"type": 2, "style": 1, "label": label, "custom_id": label})
		}
		out["components"] = []any{map[string]any{"type": 1, "components": buttons}}
	}
	if len(m.reactions) > 0 {
		reactions := []any{}
		for emoji, members := range m.reactions {
			name, id, _ := strings.Cut(emoji, ":")
			reactions = append(reactions, map[string]any{
				"count": members + 1, "me": true, "emoji": map[string]any{"id": id, "name": name},
			})
		}
		out["reactions"] = reactions
	}
	return out
}

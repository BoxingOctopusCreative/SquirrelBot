// Package discordmock is a Discord REST stand-in for tests.
// Point a discordgo session's HTTP client at it with NewTransport.
package discordmock

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// User is a Discord account the OAuth routes can return.
type User struct {
	ID         string
	Username   string
	GlobalName string
}

// UserGuild is one server listed by users/@me/guilds.
type UserGuild struct {
	ID          string
	Name        string
	Icon        string
	Owner       bool
	Permissions string
}

// Member is a guild member stored by the mock.
type Member struct {
	ID         string
	Username   string
	GlobalName string
	Nick       string
	Roles      []string
	Bot        bool
	Timeout    *time.Time
}

// Channel is a guild or DM channel stored by the mock.
type Channel struct {
	ID               string
	GuildID          string
	Name             string
	Type             int
	ParentID         string
	RateLimitPerUser int
}

// Message is a channel message stored by the mock.
type Message struct {
	ID           string
	ChannelID    string
	AuthorID     string
	Content      string
	MentionUsers []string
	MentionRoles []string
	MentionParse []string
	CustomIDs    []string
	Labels       []string
	// RemovedReactions lists "emoji|userID" for each member reaction the bot removed.
	RemovedReactions []string
}

// Server answers the Discord REST and OAuth calls the bot and dashboard make.
type Server struct {
	mu           sync.Mutex
	access       string
	refresh      string
	tokens       map[string]tokenUser
	guilds       map[string]*guildState
	channels     map[string]*channelState
	messages     map[string]*messageState
	interactions map[string]*interactionState
	requests     map[string]int
	tokensByID   map[string]string
	nextID       int64
}

type tokenUser struct {
	user   User
	guilds []UserGuild
}

type guildState struct {
	id      string
	name    string
	ownerID string
	roles   map[string]*roleState
	members map[string]*memberState
	emojis  []emojiState
	// roleStatus is the error every role change gets. 0 lets them through.
	roleStatus int
}

type roleState struct {
	id          string
	name        string
	position    int
	managed     bool
	permissions string
}

type memberState struct {
	id         string
	username   string
	globalName string
	nick       string
	roles      []string
	bot        bool
	timeout    *time.Time
}

type channelState struct {
	id         string
	guildID    string
	name       string
	kind       int
	parentID   string
	rateLimit  int
	forbidden  bool
	editStatus int
	overwrites map[string]permBits
	// thread is set for a thread or forum post.
	thread *threadState
	// recipient is the user a DM channel was opened with.
	recipient string
}

type threadState struct {
	lastMessageID string
	archived      bool
	locked        bool
	pinned        bool
	changed       time.Time
}

type permBits struct {
	member bool
	allow  int64
	deny   int64
}

type messageState struct {
	id           string
	channelID    string
	authorID     string
	content      string
	timestamp    time.Time
	bot          bool
	pinned       bool
	mentionUsers []string
	mentionRoles []string
	mentionParse []string
	customIDs    []string
	labels       []string
	embeds       []mockEmbed

	removedReactions []string
	// reactions holds the emoji the bot added and how many members added it too.
	reactions map[string]int
}

// Requests counts the calls to one route, such as "GET guilds/1/roles".
func (s *Server) Requests(route string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests[route]
}

type interactionState struct {
	id        string
	content   string
	title     string
	customIDs []string
	edits     []string
}

type emojiState struct {
	id       string
	name     string
	animated bool
}

// New returns an empty Discord stand-in.
func New() *Server {
	return &Server{
		tokens:       map[string]tokenUser{},
		guilds:       map[string]*guildState{},
		channels:     map[string]*channelState{},
		messages:     map[string]*messageState{},
		interactions: map[string]*interactionState{},
		tokensByID:   map[string]string{},
		requests:     map[string]int{},
		nextID:       130000000000000000,
	}
}

// SetOAuth chooses the tokens returned by the authorization-code exchange.
func (s *Server) SetOAuth(access, refresh string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.access = access
	s.refresh = refresh
}

// AddToken registers a bearer token for users/@me and users/@me/guilds.
func (s *Server) AddToken(access string, user User, guilds []UserGuild) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[access] = tokenUser{user: user, guilds: append([]UserGuild{}, guilds...)}
}

// AddGuild stores a server. Later calls replace the same id.
func (s *Server) AddGuild(id, name, ownerID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.guilds[id] = &guildState{
		id: id, name: name, ownerID: ownerID,
		roles: map[string]*roleState{}, members: map[string]*memberState{},
	}
}

// AddRole stores a role on a guild that AddGuild already created.
func (s *Server) AddRole(guildID, id, name string, position int, managed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	guild := s.guilds[guildID]
	if guild == nil {
		return
	}
	guild.roles[id] = &roleState{id: id, name: name, position: position, managed: managed, permissions: "0"}
}

// SetRolePermissions gives a role server-wide permission bits. A new role has none.
func (s *Server) SetRolePermissions(guildID, roleID string, bits int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if guild := s.guilds[guildID]; guild != nil && guild.roles[roleID] != nil {
		guild.roles[roleID].permissions = strconv.FormatInt(bits, 10)
	}
}

// SetOverwrite gives a role or member its own permissions in a channel.
func (s *Server) SetOverwrite(channelID, id string, allow, deny int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if channel := s.channels[channelID]; channel != nil {
		if channel.overwrites == nil {
			channel.overwrites = map[string]permBits{}
		}
		guild := s.guilds[channel.guildID]
		channel.overwrites[id] = permBits{member: guild != nil && guild.members[id] != nil, allow: allow, deny: deny}
	}
}

// Overwrites describes every role and member permission set on a channel, by id.
func (s *Server) Overwrites(channelID string) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	if channel := s.channels[channelID]; channel != nil {
		for id, bits := range channel.overwrites {
			out[id] = fmt.Sprintf("member %v allow %d deny %d", bits.member, bits.allow, bits.deny)
		}
	}
	return out
}

// ParentID returns the category a channel is in, or nothing.
func (s *Server) ParentID(channelID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if channel := s.channels[channelID]; channel != nil {
		return channel.parentID
	}
	return ""
}

// FailChannelEdits answers edits to a channel with an error status until it is set back
// to 0. A 5xx answer comes after the edit is made, as when Discord's reply gets lost.
func (s *Server) FailChannelEdits(channelID string, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if channel := s.channels[channelID]; channel != nil {
		channel.editStatus = status
	}
}

// React adds members' reactions to a message that has one from the bot.
func (s *Server) React(messageID, emoji string, members int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if item := s.messages[messageID]; item != nil && item.reactions != nil {
		item.reactions[emoji] += members
	}
}

// RemoveMessage deletes a message, as a moderator would in Discord.
func (s *Server) RemoveMessage(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.messages, id)
}

// AddChannel stores a channel and returns its id.
func (s *Server) AddChannel(guildID, id, name string, kind int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" {
		id = s.allocID()
	}
	s.channels[id] = &channelState{id: id, guildID: guildID, name: name, kind: kind}
	return id
}

// AddChildChannel stores a text channel under a category and returns its id.
func (s *Server) AddChildChannel(guildID, parentID, name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.allocID()
	s.channels[id] = &channelState{id: id, guildID: guildID, name: name, kind: 0, parentID: parentID}
	return id
}

// AddMember stores a guild member.
func (s *Server) AddMember(guildID string, member Member) {
	s.mu.Lock()
	defer s.mu.Unlock()
	guild := s.guilds[guildID]
	if guild == nil {
		return
	}
	roles := append([]string{}, member.Roles...)
	var timeout *time.Time
	if member.Timeout != nil {
		copied := *member.Timeout
		timeout = &copied
	}
	guild.members[member.ID] = &memberState{
		id: member.ID, username: member.Username, globalName: member.GlobalName,
		nick: member.Nick, roles: roles, bot: member.Bot, timeout: timeout,
	}
}

// AddEmoji stores a custom emoji.
func (s *Server) AddEmoji(guildID, id, name string, animated bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	guild := s.guilds[guildID]
	if guild == nil {
		return
	}
	guild.emojis = append(guild.emojis, emojiState{id: id, name: name, animated: animated})
}

// AddMessage stores a message and returns its id.
func (s *Server) AddMessage(channelID, authorID, content string) string {
	return s.AddMessageAt(channelID, authorID, content, time.Now().UTC(), false, false)
}

// AddMessageAt stores a message with an explicit timestamp, bot flag, and pin.
func (s *Server) AddMessageAt(channelID, authorID, content string, at time.Time, bot, pinned bool) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.messageID(at)
	s.messages[id] = &messageState{
		id: id, channelID: channelID, authorID: authorID, content: content,
		timestamp: at.UTC(), bot: bot, pinned: pinned,
	}
	return id
}

// Thread is a thread or forum post stored by the mock.
type Thread struct {
	Name     string
	Private  bool
	Archived bool
	Locked   bool
	Pinned   bool
	// LastPost is when the newest message was sent.
	LastPost time.Time
	// Changed is when the thread was last archived or reopened. Zero means at LastPost.
	Changed time.Time
}

// AddThread stores a thread under a channel and returns its id.
func (s *Server) AddThread(guildID, parentID string, thread Thread) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.messageID(thread.LastPost.Add(-time.Hour))
	kind := 11
	if thread.Private {
		kind = 12
	}
	if thread.Changed.IsZero() {
		thread.Changed = thread.LastPost
	}
	s.channels[id] = &channelState{
		id: id, guildID: guildID, name: thread.Name, kind: kind, parentID: parentID,
		thread: &threadState{
			lastMessageID: s.messageID(thread.LastPost), archived: thread.Archived, locked: thread.Locked,
			pinned: thread.Pinned, changed: thread.Changed.UTC(),
		},
	}
	return id
}

// ThreadStatus reports whether a thread still exists, and its archived and locked flags.
func (s *Server) ThreadStatus(id string) (exists, archived, locked bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	channel := s.channels[id]
	if channel == nil || channel.thread == nil {
		return false, false, false
	}
	return true, channel.thread.archived, channel.thread.locked
}

// ChannelByName finds a guild channel by its stored name.
func (s *Server) ChannelByName(guildID, name string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, channel := range s.channels {
		if channel.guildID == guildID && channel.name == name {
			return channel.id, true
		}
	}
	return "", false
}

// Denies reports whether a channel overwrite denies a permission bit.
func (s *Server) Denies(channelID, id string, bit int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	channel := s.channels[channelID]
	if channel == nil {
		return false
	}
	return channel.overwrites[id].deny&bit != 0
}

// Allows reports whether a channel overwrite allows a permission bit.
func (s *Server) Allows(channelID, id string, bit int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	channel := s.channels[channelID]
	if channel == nil {
		return false
	}
	return channel.overwrites[id].allow&bit != 0
}

// RemoveChannel drops a channel. Later message reads report it unknown.
func (s *Server) RemoveChannel(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.channels, id)
}

// ForbidChannel makes message reads and deletes return a permissions error.
func (s *Server) ForbidChannel(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if channel := s.channels[id]; channel != nil {
		channel.forbidden = true
	}
}

// Member returns a copy of a guild member.
func (s *Server) Member(guildID, userID string) (Member, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	guild := s.guilds[guildID]
	if guild == nil {
		return Member{}, false
	}
	member := guild.members[userID]
	if member == nil {
		return Member{}, false
	}
	return member.copy(), true
}

// Channel returns a copy of a channel.
func (s *Server) Channel(id string) (Channel, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	channel := s.channels[id]
	if channel == nil {
		return Channel{}, false
	}
	return channel.copy(), true
}

// Messages returns the messages in a channel, newest first.
func (s *Server) Messages(channelID string) []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.messageCopies(channelID)
}

// DMs returns every message sent in DM channels opened with a user, newest first
// within each channel.
func (s *Server) DMs(userID string) []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Message{}
	for id, channel := range s.channels {
		if channel.kind == 1 && channel.recipient == userID {
			out = append(out, s.messageCopies(id)...)
		}
	}
	return out
}

// InteractionCustomIDs returns button and modal ids from the callback.
func (s *Server) InteractionCustomIDs(id string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := s.interactions[id]
	if item == nil {
		return nil
	}
	return append([]string{}, item.customIDs...)
}

// InteractionTitle returns the modal title from the callback. A message reply has none.
func (s *Server) InteractionTitle(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := s.interactions[id]
	if item == nil {
		return ""
	}
	return item.title
}

// InteractionContent returns the latest reply for an interaction.
// An edit replaces the original callback text.
func (s *Server) InteractionContent(id string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := s.interactions[id]
	if item == nil {
		return "", false
	}
	if len(item.edits) > 0 {
		return item.edits[len(item.edits)-1], true
	}
	return item.content, true
}

// ServeHTTP implements the Discord routes the app calls.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 2 || parts[0] != "api" {
		s.miss(w, r)
		return
	}
	if parts[1] == "v9" || parts[1] == "v10" {
		s.rest(w, r, parts[2:])
		return
	}
	s.oauth(w, r, parts[1:])
}

func (s *Server) oauth(w http.ResponseWriter, r *http.Request, parts []string) {
	switch strings.Join(parts, "/") {
	case "oauth2/token":
		s.mu.Lock()
		access, refresh := s.access, s.refresh
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"access_token":  access,
			"refresh_token": refresh,
			"token_type":    "Bearer",
			"expires_in":    3600,
		})
	case "users/@me":
		user, ok := s.userFor(bearer(r))
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"message": "401: Unauthorized"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id": user.ID, "username": user.Username, "global_name": user.GlobalName, "avatar": "",
		})
	case "users/@me/guilds":
		token, ok := s.tokenFor(bearer(r))
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"message": "401: Unauthorized"})
			return
		}
		out := make([]any, 0, len(token.guilds))
		for _, guild := range token.guilds {
			out = append(out, map[string]any{
				"id": guild.ID, "name": guild.Name, "icon": guild.Icon,
				"owner": guild.Owner, "permissions": guild.Permissions,
			})
		}
		writeJSON(w, http.StatusOK, out)
	default:
		s.miss(w, r)
	}
}

func (s *Server) rest(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 0 {
		s.miss(w, r)
		return
	}
	s.mu.Lock()
	s.requests[r.Method+" "+strings.Join(parts, "/")]++
	s.mu.Unlock()
	switch parts[0] {
	case "guilds":
		s.guildRoute(w, r, parts[1:])
	case "channels":
		s.channelRoute(w, r, parts[1:])
	case "users":
		s.userRoute(w, r, parts[1:])
	case "interactions":
		s.interactionRoute(w, r, parts[1:])
	case "webhooks":
		s.webhookRoute(w, r, parts[1:])
	case "applications":
		s.applicationRoute(w, r, parts[1:])
	default:
		s.miss(w, r)
	}
}

func (s *Server) userFor(access string) (User, bool) {
	token, ok := s.tokenFor(access)
	if !ok {
		return User{}, false
	}
	return token.user, true
}

func (s *Server) tokenFor(access string) (tokenUser, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, ok := s.tokens[access]
	return token, ok
}

func (s *Server) allocID() string {
	return strconv.FormatInt(atomic.AddInt64(&s.nextID, 1), 10)
}

const discordEpochMs = 1420070400000

// messageID encodes the post time the way Discord does, so a before= query
// built from a time finds the messages posted earlier.
func (s *Server) messageID(at time.Time) string {
	ms := at.UnixMilli() - discordEpochMs
	if ms < 0 {
		ms = 0
	}
	seq := uint64(atomic.AddInt64(&s.nextID, 1)) & 0x3FFFFF
	return strconv.FormatUint(uint64(ms)<<22|seq, 10)
}

func (m memberState) copy() Member {
	var timeout *time.Time
	if m.timeout != nil {
		copied := *m.timeout
		timeout = &copied
	}
	return Member{
		ID: m.id, Username: m.username, GlobalName: m.globalName, Nick: m.nick,
		Roles: append([]string{}, m.roles...), Bot: m.bot, Timeout: timeout,
	}
}

func (c channelState) copy() Channel {
	return Channel{ID: c.id, GuildID: c.guildID, Name: c.name, Type: c.kind, ParentID: c.parentID, RateLimitPerUser: c.rateLimit}
}

func bearer(r *http.Request) string {
	value := r.Header.Get("Authorization")
	value = strings.TrimPrefix(value, "Bearer ")
	return strings.TrimPrefix(value, "Bot ")
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	if body == nil {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (s *Server) miss(w http.ResponseWriter, r *http.Request) {
	log.Printf("discord mock: unhandled %s %s", r.Method, r.URL.RequestURI())
	writeJSON(w, http.StatusNotFound, map[string]any{"message": "Unknown", "code": 0})
}

func readJSON(r *http.Request, dest any) bool {
	media := r.Header.Get("Content-Type")
	if media != "" && !strings.Contains(media, "json") {
		_, _ = io.Copy(io.Discard, r.Body)
		return false
	}
	return json.NewDecoder(r.Body).Decode(dest) == nil
}

// FailRoleChanges makes giving and taking roles fail with a status until it is 0 again.
func (s *Server) FailRoleChanges(guildID string, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if guild := s.guilds[guildID]; guild != nil {
		guild.roleStatus = status
	}
}

// RemoveMember takes a member out of a server.
func (s *Server) RemoveMember(guildID, userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if guild := s.guilds[guildID]; guild != nil {
		delete(guild.members, userID)
	}
}

// RemoveRole deletes a role from a server, its members and its channels.
func (s *Server) RemoveRole(guildID, roleID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	guild := s.guilds[guildID]
	if guild == nil {
		return
	}
	delete(guild.roles, roleID)
	for _, member := range guild.members {
		member.roles = slices.DeleteFunc(member.roles, func(id string) bool { return id == roleID })
	}
	for _, channel := range s.channels {
		if channel.guildID == guildID {
			delete(channel.overwrites, roleID)
		}
	}
}

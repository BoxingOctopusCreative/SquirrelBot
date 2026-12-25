package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/secretbox"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/version"
	"github.com/gofiber/fiber/v2"
)

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	Error        string `json:"error"`
}

type discordUser struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	GlobalName string `json:"global_name"`
	Avatar     string `json:"avatar"`
}

type discordGuild struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Icon        string        `json:"icon"`
	Owner       bool          `json:"owner"`
	Permissions jsonIntString `json:"permissions"`
}

// jsonIntString reads a JSON string or number as text.
// Discord sends guild permission bits as a number in some responses and a string in others.
type jsonIntString string

func (v *jsonIntString) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*v = ""
		return nil
	}
	if data[0] == '"' {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		*v = jsonIntString(text)
		return nil
	}
	if data[0] == '-' || (data[0] >= '0' && data[0] <= '9') {
		*v = jsonIntString(data)
		return nil
	}
	return errors.New("expected a string or number")
}

const botInvitePermissions = "1391905205334"

const (
	// loginScopes identifies the user and lists servers they can manage.
	// It leaves out the bot scope so Discord does not ask them to install SquirrelBot.
	loginScopes = "identify guilds"
	// inviteScopes is the same sign-in, plus permission to add the bot to one server.
	inviteScopes = "identify guilds bot applications.commands"
)

func discordAuthorizeURL(clientID, redirectURI, state string, invite bool) string {
	query := url.Values{}
	query.Set("client_id", clientID)
	query.Set("redirect_uri", redirectURI)
	query.Set("response_type", "code")
	query.Set("state", state)
	query.Set("prompt", "consent")
	scopes := loginScopes
	if invite {
		query.Set("permissions", botInvitePermissions)
		query.Set("integration_type", "0")
		scopes = inviteScopes
	}
	// Discord's authorize page splits scopes on %20. url.Values encodes a space as +.
	scope := strings.ReplaceAll(url.QueryEscape(scopes), "+", "%20")
	return "https://discord.com/oauth2/authorize?" + query.Encode() + "&scope=" + scope
}

func (s *Server) startLogin(c *fiber.Ctx) error {
	return s.beginOAuth(c, false)
}

func (s *Server) startInvite(c *fiber.Ctx) error {
	return s.beginOAuth(c, true)
}

func (s *Server) beginOAuth(c *fiber.Ctx, invite bool) error {
	state, err := randomID()
	if err != nil {
		return s.serverError(c, err, "Could not start sign-in.")
	}
	s.setCookie(c, stateCookie, state, time.Now().Add(10*time.Minute))
	return c.Redirect(discordAuthorizeURL(s.cfg.DiscordClientID, s.cfg.PublicURL+"/auth/discord/callback", state, invite), fiber.StatusFound)
}

func (s *Server) finishLogin(c *fiber.Ctx) error {
	if req, ok := s.agentSignIn(c); ok {
		return s.finishAgentSignIn(c, req)
	}
	if c.Query("error") != "" {
		return c.Redirect("/?error=denied", fiber.StatusFound)
	}
	if c.Cookies(stateCookie) == "" || c.Cookies(stateCookie) != c.Query("state") || c.Query("code") == "" {
		return c.Redirect("/?error=state", fiber.StatusFound)
	}
	s.clearCookie(c, stateCookie)
	tok, err := s.exchange(c.UserContext(), url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {c.Query("code")},
		"redirect_uri": {s.cfg.PublicURL + "/auth/discord/callback"},
	})
	if err != nil {
		s.log.Warn("oauth exchange", "err", err)
		return c.Redirect("/?error=oauth", fiber.StatusFound)
	}
	user, err := s.discordMe(c.UserContext(), tok.AccessToken)
	if err != nil {
		return c.Redirect("/?error=oauth", fiber.StatusFound)
	}
	session, err := s.newSession(user, tok)
	if err != nil {
		return c.Redirect("/?error=oauth", fiber.StatusFound)
	}
	if err := s.store.SaveSession(c.UserContext(), session); err != nil {
		s.log.Error("save session", "err", err)
		return c.Redirect("/?error=oauth", fiber.StatusFound)
	}
	s.setCookie(c, sessionCookie, session.ID, session.ExpiresAt)
	if guildID := c.Query("guild_id"); s.bot != nil && domain.ValidSnowflake(guildID) {
		if err := s.bot.RememberGuild(c.UserContext(), guildID); err != nil {
			s.log.Warn("invited guild", "err", err)
		}
	}
	return c.Redirect("/app", fiber.StatusFound)
}

func (s *Server) logout(c *fiber.Ctx) error {
	if id := c.Cookies(sessionCookie); id != "" {
		_ = s.store.DeleteSession(c.UserContext(), id)
		s.access.drop(id)
	}
	s.clearCookie(c, sessionCookie)
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) exchange(ctx context.Context, values url.Values) (tokenResponse, error) {
	values.Set("client_id", s.cfg.DiscordClientID)
	values.Set("client_secret", s.cfg.DiscordClientSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://discord.com/api/oauth2/token", strings.NewReader(values.Encode()))
	if err != nil {
		return tokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "SquirrelBot (https://github.com/BoxingOctopusCreative/SquirrelBot)")
	res, err := s.client.Do(req)
	if err != nil {
		return tokenResponse{}, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return tokenResponse{}, err
	}
	var tok tokenResponse
	if err := json.Unmarshal(body, &tok); err != nil {
		return tokenResponse{}, fmt.Errorf("discord token status %d: %w", res.StatusCode, err)
	}
	if res.StatusCode == http.StatusBadRequest || res.StatusCode == http.StatusUnauthorized {
		return tokenResponse{}, fmt.Errorf("discord token status %d: %w", res.StatusCode, errUnauthorized)
	}
	if res.StatusCode >= 300 || tok.AccessToken == "" {
		return tokenResponse{}, fmt.Errorf("discord token status %d", res.StatusCode)
	}
	return tok, nil
}

func (s *Server) discordMe(ctx context.Context, access string) (discordUser, error) {
	var user discordUser
	err := s.discordGet(ctx, access, "https://discord.com/api/users/@me", &user)
	return user, err
}

func (s *Server) discordGuilds(ctx context.Context, access string) ([]discordGuild, error) {
	var guilds []discordGuild
	err := s.discordGet(ctx, access, "https://discord.com/api/users/@me/guilds", &guilds)
	return guilds, err
}

func (s *Server) discordGet(ctx context.Context, access, endpoint string, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("User-Agent", "SquirrelBot (https://github.com/BoxingOctopusCreative/SquirrelBot)")
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return err
	}
	if res.StatusCode == http.StatusUnauthorized {
		return errUnauthorized
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("discord status %d", res.StatusCode)
	}
	return json.Unmarshal(body, dest)
}

var errUnauthorized = errors.New("unauthorized")

func (s *Server) newSession(user discordUser, tok tokenResponse) (store.Session, error) {
	id, err := randomID()
	if err != nil {
		return store.Session{}, err
	}
	access, err := secretbox.Seal(s.key, tok.AccessToken)
	if err != nil {
		return store.Session{}, err
	}
	refresh, err := secretbox.Seal(s.key, tok.RefreshToken)
	if err != nil {
		return store.Session{}, err
	}
	name := user.GlobalName
	if name == "" {
		name = user.Username
	}
	expires := 7 * 24 * time.Hour
	if tok.ExpiresIn > 0 {
		expires = time.Duration(tok.ExpiresIn) * time.Second
	}
	return store.Session{
		ID:             id,
		UserID:         user.ID,
		Username:       name,
		Avatar:         user.Avatar,
		AccessToken:    access,
		RefreshToken:   refresh,
		TokenExpiresAt: time.Now().Add(expires),
		ExpiresAt:      time.Now().Add(14 * 24 * time.Hour),
	}, nil
}

func (s *Server) requireSession(c *fiber.Ctx) error {
	// A request that dispatch made for an agent arrives with its session already checked.
	if session, ok := c.Locals(agentSessionKey{}).(store.Session); ok {
		c.Locals("session", session)
		return c.Next()
	}
	session, err := s.openSession(c.UserContext(), c.Cookies(sessionCookie))
	if err != nil {
		return fail(c, fiber.StatusUnauthorized, "Sign in again.")
	}
	c.Locals("session", session)
	return c.Next()
}

// openSession loads a session with its Discord tokens decrypted, refreshing them when they
// are about to run out. It returns errUnauthorized when the person has to sign in again,
// and another error when something else went wrong and a retry could work.
func (s *Server) openSession(ctx context.Context, id string) (store.Session, error) {
	session, err := s.readSession(ctx, id)
	if err != nil || !needsRefresh(session) {
		return session, err
	}
	// Discord accepts each refresh token once, so parallel requests must not both use it.
	unlock := s.access.lock(id)
	defer unlock()
	session, err = s.readSession(ctx, id)
	if err != nil || !needsRefresh(session) {
		return session, err
	}
	tok, err := s.exchange(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {session.RefreshToken},
	})
	if err != nil {
		if errors.Is(err, errUnauthorized) {
			_ = s.store.DeleteSession(ctx, session.ID)
			return store.Session{}, errUnauthorized
		}
		return store.Session{}, err
	}
	if tok.RefreshToken == "" {
		tok.RefreshToken = session.RefreshToken
	}
	updated, err := s.newSession(discordUser{ID: session.UserID, Username: session.Username, Avatar: session.Avatar}, tok)
	if err != nil {
		return store.Session{}, err
	}
	updated.ID = session.ID
	updated.ExpiresAt = session.ExpiresAt
	if err := s.store.SaveSession(ctx, updated); err != nil {
		return store.Session{}, err
	}
	updated.AccessToken = tok.AccessToken
	updated.RefreshToken = tok.RefreshToken
	return updated, nil
}

func needsRefresh(session store.Session) bool {
	return time.Until(session.TokenExpiresAt) < 2*time.Minute && session.RefreshToken != ""
}

// readSession loads a session and decrypts its Discord tokens.
func (s *Server) readSession(ctx context.Context, id string) (store.Session, error) {
	if id == "" {
		return store.Session{}, errUnauthorized
	}
	session, err := s.store.GetSession(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return store.Session{}, errUnauthorized
	}
	if err != nil {
		return store.Session{}, err
	}
	if session.AccessToken, err = secretbox.Open(s.key, session.AccessToken); err != nil {
		return store.Session{}, errUnauthorized
	}
	if session.RefreshToken != "" {
		if session.RefreshToken, err = secretbox.Open(s.key, session.RefreshToken); err != nil {
			return store.Session{}, errUnauthorized
		}
	}
	return session, nil
}

func (s *Server) requireSameOrigin(c *fiber.Ctx) error {
	switch c.Method() {
	case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
		return c.Next()
	}
	if c.Get("Origin") != s.cfg.Origin() {
		return fail(c, fiber.StatusForbidden, "Cross-site request blocked.")
	}
	return c.Next()
}

func (s *Server) requireGuild(c *fiber.Ctx) error {
	guildID := c.Params("guildID")
	if !domain.ValidSnowflake(guildID) {
		return fail(c, fiber.StatusNotFound, "Unknown server.")
	}
	session := c.Locals("session").(store.Session)
	perms, inGuild := s.permissions(c, session, guildID)
	manageServer := inGuild && domain.CanManageGuild(perms)
	if !manageServer {
		if !inGuild {
			return fail(c, fiber.StatusForbidden, "You need Manage Server, or a role chosen for dashboard access.")
		}
		allowed, err := s.holdsManagerRole(c, guildID, session.UserID)
		if err != nil {
			return managerRoleError(c, err)
		}
		if !allowed {
			return fail(c, fiber.StatusForbidden, "You need Manage Server, or a role chosen for dashboard access.")
		}
	}
	if _, err := s.store.GetGuild(c.UserContext(), guildID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fail(c, fiber.StatusNotFound, "SquirrelBot is not in that server.")
		}
		return s.serverError(c, err, "Could not load that server.")
	}
	c.Locals("guildID", guildID)
	c.Locals("manageServer", manageServer)
	return c.Next()
}

// holdsManagerRole is true when the member has a role saved for dashboard access.
// OAuth guild permissions do not include role ids, so the bot looks the member up.
func (s *Server) holdsManagerRole(c *fiber.Ctx, guildID, userID string) (bool, error) {
	allowed, err := s.store.ManagerRoleIDs(c.UserContext(), guildID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && len(allowed) == 0) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	held, err := s.memberRoleIDs(guildID, userID)
	if err != nil {
		return false, err
	}
	return domain.SharesRole(held, allowed), nil
}

func (s *Server) memberRoleIDs(guildID, userID string) ([]string, error) {
	if ids, ok := s.roles.get(guildID, userID); ok {
		return ids, nil
	}
	if err := s.requireBot(); err != nil {
		return nil, err
	}
	member, err := s.bot.Session().GuildMember(guildID, userID)
	if err != nil {
		return nil, err
	}
	ids := member.Roles
	if ids == nil {
		ids = []string{}
	}
	s.roles.set(guildID, userID, ids)
	return ids, nil
}

func managerRoleError(c *fiber.Ctx, err error) error {
	if errors.Is(err, errBotNotReady) {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	return fail(c, fiber.StatusBadGateway, "Discord could not confirm your roles in that server.")
}

func (s *Server) permissions(c *fiber.Ctx, session store.Session, guildID string) (int64, bool) {
	list, err := s.sessionGuilds(c.UserContext(), session)
	if err != nil {
		return 0, false
	}
	for _, guild := range list {
		if guild.ID == guildID {
			return guildBits(guild), true
		}
	}
	return 0, false
}

// sessionGuilds lists the servers Discord shows for this session.
// Discord rate-limits users/@me/guilds per user, and one dashboard load asks for it from
// parallel requests. Requests for the same session share one Discord call, and a failed
// refresh reuses the last list until it goes stale.
func (s *Server) sessionGuilds(ctx context.Context, session store.Session) ([]discordGuild, error) {
	unlock := s.access.lock(session.ID)
	defer unlock()
	if list, ok := s.access.get(session.ID); ok {
		return list, nil
	}
	list, err := s.discordGuilds(ctx, session.AccessToken)
	if err != nil {
		if !errors.Is(err, errUnauthorized) {
			if last, ok := s.access.last(session.ID); ok {
				s.log.Warn("discord guilds, using last list", "err", err)
				return last, nil
			}
		}
		return nil, err
	}
	s.access.set(session.ID, list)
	return list, nil
}

func guildBits(guild discordGuild) int64 {
	bits, _ := strconv.ParseInt(string(guild.Permissions), 10, 64)
	if guild.Owner {
		bits |= domain.PermAdministrator
	}
	return bits
}

func (s *Server) me(c *fiber.Ctx) error {
	session := c.Locals("session").(store.Session)
	return c.JSON(fiber.Map{
		"id":        session.UserID,
		"username":  session.Username,
		"avatarUrl": avatarURL(session.UserID, session.Avatar),
		"version":   version.String(),
	})
}

func (s *Server) guilds(c *fiber.Ctx) error {
	session := c.Locals("session").(store.Session)
	list, err := s.sessionGuilds(c.UserContext(), session)
	if err != nil {
		if errors.Is(err, errUnauthorized) {
			return fail(c, fiber.StatusUnauthorized, "Sign in again.")
		}
		s.log.Warn("discord guilds", "err", err)
		return fail(c, fiber.StatusBadGateway, "Discord did not return your servers.")
	}
	type item struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		IconURL string `json:"iconUrl"`
	}
	out := []item{}
	for _, guild := range list {
		bits := guildBits(guild)
		if _, err := s.store.GetGuild(c.UserContext(), guild.ID); err != nil {
			continue
		}
		if !domain.CanManageGuild(bits) {
			allowed, err := s.holdsManagerRole(c, guild.ID, session.UserID)
			if err != nil || !allowed {
				if err != nil {
					s.log.Warn("dashboard role", "guild", guild.ID, "err", err)
				}
				continue
			}
		}
		out = append(out, item{ID: guild.ID, Name: guild.Name, IconURL: iconURL(guild.ID, guild.Icon)})
	}
	return c.JSON(fiber.Map{"guilds": out})
}

func avatarURL(userID, hash string) string {
	if hash == "" || !domain.ValidSnowflake(userID) {
		return ""
	}
	return "https://cdn.discordapp.com/avatars/" + userID + "/" + hash + ".png"
}

func iconURL(guildID, hash string) string {
	if hash == "" || !domain.ValidSnowflake(guildID) {
		return ""
	}
	return "https://cdn.discordapp.com/icons/" + guildID + "/" + hash + ".png"
}

func (s *Server) setCookie(c *fiber.Ctx, name, value string, expires time.Time) {
	c.Cookie(&fiber.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		HTTPOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: "Lax",
	})
}

func (s *Server) clearCookie(c *fiber.Ctx, name string) {
	c.Cookie(&fiber.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		HTTPOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: "Lax",
	})
}

func randomID() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

const (
	accessFresh = 45 * time.Second
	// accessStale bounds how long a revoked permission can survive while Discord refuses refreshes.
	accessStale = 5 * time.Minute
)

type accessCache struct {
	mu    sync.Mutex
	items map[string]accessEntry
	busy  map[string]*accessLock
}

type accessEntry struct {
	guilds  []discordGuild
	fetched time.Time
}

type accessLock struct {
	mu      sync.Mutex
	waiters int
}

func newAccessCache() *accessCache {
	return &accessCache{items: map[string]accessEntry{}, busy: map[string]*accessLock{}}
}

// lock holds off other requests for the same session until the returned func runs.
func (c *accessCache) lock(sessionID string) func() {
	c.mu.Lock()
	l := c.busy[sessionID]
	if l == nil {
		l = &accessLock{}
		c.busy[sessionID] = l
	}
	l.waiters++
	c.mu.Unlock()
	l.mu.Lock()
	return func() {
		l.mu.Unlock()
		c.mu.Lock()
		l.waiters--
		if l.waiters == 0 {
			delete(c.busy, sessionID)
		}
		c.mu.Unlock()
	}
}

func (c *accessCache) get(sessionID string) ([]discordGuild, bool) {
	return c.within(sessionID, accessFresh)
}

func (c *accessCache) last(sessionID string) ([]discordGuild, bool) {
	return c.within(sessionID, accessStale)
}

func (c *accessCache) within(sessionID string, age time.Duration) ([]discordGuild, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.items[sessionID]
	if !ok || time.Since(entry.fetched) > age {
		return nil, false
	}
	return entry.guilds, true
}

func (c *accessCache) set(sessionID string, guilds []discordGuild) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) > 500 {
		c.items = map[string]accessEntry{}
	}
	c.items[sessionID] = accessEntry{guilds: guilds, fetched: time.Now()}
}

func (c *accessCache) drop(sessionID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.items, sessionID)
}

type memberRoleCache struct {
	mu    sync.Mutex
	items map[string]memberRoleEntry
}

type memberRoleEntry struct {
	roles []string
	exp   time.Time
}

func newMemberRoleCache() *memberRoleCache {
	return &memberRoleCache{items: map[string]memberRoleEntry{}}
}

func memberRoleKey(guildID, userID string) string {
	return guildID + "/" + userID
}

func (c *memberRoleCache) get(guildID, userID string) ([]string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.items[memberRoleKey(guildID, userID)]
	if !ok || time.Now().After(entry.exp) {
		return nil, false
	}
	return entry.roles, true
}

func (c *memberRoleCache) set(guildID, userID string, roles []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) > 500 {
		c.items = map[string]memberRoleEntry{}
	}
	c.items[memberRoleKey(guildID, userID)] = memberRoleEntry{roles: roles, exp: time.Now().Add(45 * time.Second)}
}

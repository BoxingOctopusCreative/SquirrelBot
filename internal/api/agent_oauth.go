package api

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/secretbox"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
)

// An AI agent signs in with OAuth. SquirrelBot is the authorization server, and Discord says
// who the person is: the person approves the agent here, signs in with Discord, and the
// agent gets tokens that only work on /mcp. Each agent has its own Discord sign-in, so
// disconnecting one leaves the dashboard and the other agents alone.

const (
	agentCookie    = "sb_agent"
	scopeRead      = "settings:read"
	scopeWrite     = "settings:write"
	mcpPath        = "/mcp"
	agentCodeTTL   = 5 * time.Minute
	agentAccessTTL = time.Hour
	// agentIdleTTL ends a connection that has not refreshed its token in this long.
	agentIdleTTL      = 30 * 24 * time.Hour
	agentRefreshGrace = time.Minute
	maxAgentState     = 1024
	// Browsers drop a cookie over 4096 bytes, counting its name and attributes.
	maxAgentCookie = 3900
)

var pkceChallenge = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

//go:embed agent_consent.html
var consentSource string

var consentPage = template.Must(template.New("consent").Parse(consentSource))

// agentRequest is one sign-in in progress. It lives in a sealed cookie, which ties it to the
// browser that started it.
type agentRequest struct {
	State        string    `json:"s"`
	ClientHash   string    `json:"c"`
	ClientName   string    `json:"n"`
	RedirectURI  string    `json:"r"`
	ClientState  string    `json:"cs"`
	Challenge    string    `json:"p"`
	Write        bool      `json:"w"`
	Approved     bool      `json:"a"`
	ExpiresAt    time.Time `json:"e"`
	HasUserState bool      `json:"h"`
}

func (s *Server) agentRoutes() {
	origin := s.cfg.Origin()
	resource := func(c *fiber.Ctx) error {
		return publicJSON(c, fiber.Map{
			"resource":                 origin + mcpPath,
			"resource_name":            "SquirrelBot",
			"resource_documentation":   origin + "/help/server#ai-agents",
			"authorization_servers":    []string{origin},
			"scopes_supported":         []string{scopeRead, scopeWrite},
			"bearer_methods_supported": []string{"header"},
		})
	}
	s.app.Get("/.well-known/oauth-protected-resource", resource)
	s.app.Get("/.well-known/oauth-protected-resource"+mcpPath, resource)
	s.app.Get("/.well-known/oauth-authorization-server", func(c *fiber.Ctx) error {
		return publicJSON(c, fiber.Map{
			"issuer":                                         origin,
			"authorization_endpoint":                         origin + "/oauth/authorize",
			"token_endpoint":                                 origin + "/oauth/token",
			"registration_endpoint":                          origin + "/oauth/register",
			"revocation_endpoint":                            origin + "/oauth/revoke",
			"scopes_supported":                               []string{scopeRead, scopeWrite},
			"response_types_supported":                       []string{"code"},
			"response_modes_supported":                       []string{"query"},
			"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
			"code_challenge_methods_supported":               []string{"S256"},
			"token_endpoint_auth_methods_supported":          []string{"none"},
			"revocation_endpoint_auth_methods_supported":     []string{"none"},
			"client_id_metadata_document_supported":          true,
			"authorization_response_iss_parameter_supported": true,
			"service_documentation":                          origin + "/help/server#ai-agents",
		})
	})
	s.app.Get("/oauth/authorize", s.askAgentConsent)
	s.app.Post("/oauth/authorize", s.answerAgentConsent)
	s.app.Post("/oauth/token", s.agentToken)
	s.app.Post("/oauth/register", s.registerAgent)
	s.app.Post("/oauth/revoke", s.revokeAgent)
	s.app.All(mcpPath, s.serveMCP)
}

// publicJSON serves metadata that any site may read.
func publicJSON(c *fiber.Ctx, body fiber.Map) error {
	c.Set(fiber.HeaderAccessControlAllowOrigin, "*")
	c.Set(fiber.HeaderCacheControl, "public, max-age=3600")
	return c.JSON(body)
}

func oauthError(c *fiber.Ctx, status int, code, description string) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.Status(status).JSON(fiber.Map{"error": code, "error_description": description})
}

func (s *Server) registerAgent(c *fiber.Ctx) error {
	var meta clientMetadata
	if err := json.Unmarshal(c.Body(), &meta); err != nil {
		return oauthError(c, fiber.StatusBadRequest, "invalid_client_metadata", "Send client metadata as JSON.")
	}
	client, err := s.registerAgentClient(meta)
	if err != nil {
		return oauthError(c, fiber.StatusBadRequest, "invalid_redirect_uri", err.Error())
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"client_id":                  client.ID,
		"client_id_issued_at":        time.Now().Unix(),
		"client_name":                client.Name,
		"redirect_uris":              client.RedirectURIs,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}

type consentView struct {
	Name    string
	Host    string
	Local   bool
	Return  string
	State   string
	Write   bool
	Problem string
}

func (s *Server) showConsent(c *fiber.Ctx, status int, view consentView) error {
	var page bytes.Buffer
	if err := consentPage.Execute(&page, view); err != nil {
		return err
	}
	// The form's answer redirects to Discord or back to the app, and form-action would
	// block that, so it is left out. The page has no scripts and every value is escaped.
	c.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
	// The Origin check on the answer needs the browser to send the real origin.
	c.Set("Referrer-Policy", "same-origin")
	c.Set(fiber.HeaderCacheControl, "no-store")
	c.Type("html", "utf-8")
	return c.Status(status).Send(page.Bytes())
}

func (s *Server) consentProblem(c *fiber.Ctx, problem string) error {
	return s.showConsent(c, fiber.StatusBadRequest, consentView{Problem: problem})
}

func (s *Server) askAgentConsent(c *fiber.Ctx) error {
	// Fiber reuses the memory behind query values, so anything kept is copied.
	query := func(name string) string { return strings.Clone(c.Query(name)) }
	client, err := s.agentClientByID(c.UserContext(), query("client_id"))
	if err != nil {
		s.log.Warn("agent client", "err", err)
		return s.consentProblem(c, "SquirrelBot could not check which app sent you here. Start again from that app.")
	}
	redirect := query("redirect_uri")
	if !client.allowsRedirect(redirect) {
		return s.consentProblem(c, "That app asked to send you to an address it did not register. Nothing was connected.")
	}
	req := agentRequest{
		ClientHash: hashToken(client.ID), ClientName: client.Name, RedirectURI: redirect,
		ClientState: query("state"), HasUserState: c.Context().QueryArgs().Has("state"),
		Challenge: query("code_challenge"), ExpiresAt: time.Now().Add(10 * time.Minute),
	}
	if len(req.ClientState) > maxAgentState {
		return s.consentProblem(c, "That app sent a sign-in request that is too long.")
	}
	// Any app can register itself, so a redirect before the person has agreed to anything
	// would let this address forward people to any site. These problems stay on this page.
	if query("response_type") != "code" || query("code_challenge_method") != "S256" || !pkceChallenge.MatchString(req.Challenge) {
		return s.consentProblem(c, "That app sent a sign-in request SquirrelBot does not support. It needs response_type=code and an S256 code_challenge.")
	}
	if !s.isMCPResource(query("resource")) {
		return s.consentProblem(c, "That app asked for access to a different server. SquirrelBot's address is "+s.cfg.Origin()+mcpPath+".")
	}
	scopes := strings.Fields(query("scope"))
	for _, scope := range scopes {
		req.Write = req.Write || scope == scopeWrite
	}
	// An app that names none of these scopes leaves the choice to the person.
	if !req.Write && !slices.Contains(scopes, scopeRead) {
		req.Write = true
	}
	if req.State, err = randomID(); err != nil {
		return s.serverError(c, err, "Could not start sign-in.")
	}
	if ok, err := s.saveAgentRequest(c, req); err != nil {
		return s.serverError(c, err, "Could not start sign-in.")
	} else if !ok {
		return s.consentProblem(c, "That app sent a sign-in request that is too long.")
	}
	view := consentView{Name: client.Name, Host: client.Host, State: req.State, Write: req.Write}
	if target, err := url.Parse(redirect); err == nil {
		view.Local = target.Scheme != "https"
		view.Return = target.Host
	}
	return s.showConsent(c, fiber.StatusOK, view)
}

// answerAgentConsent handles the buttons on the consent page.
func (s *Server) answerAgentConsent(c *fiber.Ctx) error {
	if c.Get("Origin") != s.cfg.Origin() {
		return fail(c, fiber.StatusForbidden, "Cross-site request blocked.")
	}
	req, ok := s.agentRequest(c, c.FormValue("request"))
	if !ok {
		return s.consentProblem(c, "That sign-in ran out of time. Start again from the app.")
	}
	if c.FormValue("answer") != "allow" {
		s.clearCookie(c, agentCookie)
		return s.returnToAgent(c, req, "error", "access_denied")
	}
	req.Approved = true
	req.Write = req.Write && c.FormValue("access") == "write"
	if ok, err := s.saveAgentRequest(c, req); err != nil || !ok {
		return s.serverError(c, err, "Could not start sign-in.")
	}
	return c.Redirect(discordAuthorizeURL(s.cfg.DiscordClientID, s.cfg.PublicURL+"/auth/discord/callback", req.State, false), fiber.StatusSeeOther)
}

func (s *Server) saveAgentRequest(c *fiber.Ctx, req agentRequest) (bool, error) {
	raw, err := json.Marshal(req)
	if err != nil {
		return false, err
	}
	sealed, err := secretbox.Seal(s.key, string(raw))
	if err != nil {
		return false, err
	}
	if len(sealed) > maxAgentCookie {
		return false, nil
	}
	s.setCookie(c, agentCookie, sealed, req.ExpiresAt)
	return true, nil
}

// agentRequest reads this browser's sign-in, if state is the one it started.
func (s *Server) agentRequest(c *fiber.Ctx, state string) (agentRequest, bool) {
	sealed := c.Cookies(agentCookie)
	if sealed == "" || state == "" {
		return agentRequest{}, false
	}
	raw, err := secretbox.Open(s.key, sealed)
	if err != nil {
		return agentRequest{}, false
	}
	var req agentRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil || req.State == "" || time.Now().After(req.ExpiresAt) {
		return agentRequest{}, false
	}
	return req, subtle.ConstantTimeCompare([]byte(req.State), []byte(state)) == 1
}

// agentSignIn reports whether Discord is answering an agent's sign-in, not the dashboard's.
func (s *Server) agentSignIn(c *fiber.Ctx) (agentRequest, bool) {
	req, ok := s.agentRequest(c, c.Query("state"))
	return req, ok && req.Approved
}

func (s *Server) finishAgentSignIn(c *fiber.Ctx, req agentRequest) error {
	s.clearCookie(c, agentCookie)
	if c.Query("error") != "" || c.Query("code") == "" {
		return s.returnToAgent(c, req, "error", "access_denied")
	}
	broken := func(err error) error {
		s.log.Warn("agent sign-in", "err", err)
		return s.returnToAgent(c, req, "error", "server_error")
	}
	tok, err := s.exchange(c.UserContext(), url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {c.Query("code")},
		"redirect_uri": {s.cfg.PublicURL + "/auth/discord/callback"},
	})
	if err != nil {
		return broken(err)
	}
	user, err := s.discordMe(c.UserContext(), tok.AccessToken)
	if err != nil {
		return broken(err)
	}
	session, err := s.newSession(user, tok)
	if err != nil {
		return broken(err)
	}
	session.ExpiresAt = time.Now().Add(agentCodeTTL)
	code, err := randomID()
	if err != nil {
		return broken(err)
	}
	if err := s.store.CreateAgentConnection(c.UserContext(), store.NewAgentConnection{
		Session: session, ClientIDHash: req.ClientHash, ClientName: req.ClientName,
		RedirectURI: req.RedirectURI, CanWrite: req.Write,
		CodeHash: hashToken(code), CodeChallenge: req.Challenge,
	}); err != nil {
		return broken(err)
	}
	return s.returnToAgent(c, req, "code", code)
}

// returnToAgent sends the browser back to the app with a code or an error.
func (s *Server) returnToAgent(c *fiber.Ctx, req agentRequest, key, value string) error {
	target, err := url.Parse(req.RedirectURI)
	if err != nil {
		return s.consentProblem(c, "That app sent an address SquirrelBot could not read.")
	}
	query := target.Query()
	query.Set(key, value)
	query.Set("iss", s.cfg.Origin())
	if req.HasUserState {
		query.Set("state", req.ClientState)
	}
	target.RawQuery = query.Encode()
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.Redirect(target.String(), fiber.StatusSeeOther)
}

// isMCPResource checks which server a token is for. Older clients leave it out, and there
// is only one server here.
func (s *Server) isMCPResource(resource string) bool {
	resource = strings.TrimRight(resource, "/")
	return resource == "" || strings.EqualFold(resource, s.cfg.Origin()+mcpPath) || strings.EqualFold(resource, s.cfg.Origin())
}

func (s *Server) agentToken(c *fiber.Ctx) error {
	if !s.isMCPResource(c.FormValue("resource")) {
		return oauthError(c, fiber.StatusBadRequest, "invalid_target", "Tokens from here only work on "+s.cfg.Origin()+mcpPath+".")
	}
	clientHash := hashToken(c.FormValue("client_id"))
	access, refresh, tokens, err := newAgentTokens()
	if err != nil {
		return s.tokenFailed(c, err)
	}
	var canWrite bool
	switch c.FormValue("grant_type") {
	case "authorization_code":
		code, err := s.store.UseAgentCode(c.UserContext(), hashToken(c.FormValue("code")))
		if err != nil {
			return s.tokenFailed(c, err)
		}
		challenge := sha256.Sum256([]byte(c.FormValue("code_verifier")))
		if code.ClientIDHash != clientHash || code.RedirectURI != c.FormValue("redirect_uri") ||
			subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(challenge[:])), []byte(code.CodeChallenge)) != 1 {
			return s.tokenFailed(c, store.ErrNotFound)
		}
		if err := s.store.SetAgentTokens(c.UserContext(), code.ID, tokens); err != nil {
			return s.tokenFailed(c, err)
		}
		canWrite = code.CanWrite
	case "refresh_token":
		canWrite, err = s.store.RotateAgentTokens(c.UserContext(), hashToken(c.FormValue("refresh_token")), clientHash, agentRefreshGrace, tokens)
		if err != nil {
			return s.tokenFailed(c, err)
		}
	default:
		return oauthError(c, fiber.StatusBadRequest, "unsupported_grant_type", "Use authorization_code or refresh_token.")
	}
	scope := scopeRead
	if canWrite {
		scope += " " + scopeWrite
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.JSON(fiber.Map{
		"access_token": access, "token_type": "Bearer", "expires_in": int(agentAccessTTL.Seconds()),
		"refresh_token": refresh, "scope": scope,
	})
}

func (s *Server) tokenFailed(c *fiber.Ctx, err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return oauthError(c, fiber.StatusBadRequest, "invalid_grant", "That code or token is not valid. Connect again.")
	}
	s.log.Error("agent token", "err", err)
	return oauthError(c, fiber.StatusInternalServerError, "server_error", "Something went wrong.")
}

func (s *Server) revokeAgent(c *fiber.Ctx) error {
	if err := s.store.RevokeAgentToken(c.UserContext(), hashToken(c.FormValue("token")), hashToken(c.FormValue("client_id"))); err != nil {
		return s.tokenFailed(c, err)
	}
	return c.SendStatus(fiber.StatusOK)
}

func newAgentTokens() (access, refresh string, tokens store.AgentTokens, err error) {
	if access, err = randomID(); err != nil {
		return "", "", tokens, err
	}
	if refresh, err = randomID(); err != nil {
		return "", "", tokens, err
	}
	now := time.Now()
	return access, refresh, store.AgentTokens{
		AccessHash: hashToken(access), AccessExpiresAt: now.Add(agentAccessTTL),
		RefreshHash: hashToken(refresh), SessionExpiresAt: now.Add(agentIdleTTL),
	}, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Server) agents(c *fiber.Ctx) error {
	session := c.Locals("session").(store.Session)
	items, err := s.store.ListAgentConnections(c.UserContext(), session.UserID)
	if err != nil {
		return s.serverError(c, err, "Could not load your AI agents.")
	}
	return c.JSON(fiber.Map{"url": s.cfg.Origin() + mcpPath, "agents": items})
}

func (s *Server) disconnectAgent(c *fiber.Ctx) error {
	id, ok := pathID(c, "agentID")
	if !ok {
		return fail(c, fiber.StatusNotFound, "Unknown agent.")
	}
	session := c.Locals("session").(store.Session)
	if err := s.store.DeleteAgentConnection(c.UserContext(), session.UserID, id); errors.Is(err, store.ErrNotFound) {
		return fail(c, fiber.StatusNotFound, "Unknown agent.")
	} else if err != nil {
		return s.serverError(c, err, "Could not disconnect that agent.")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

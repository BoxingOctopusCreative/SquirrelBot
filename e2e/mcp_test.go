//go:build e2e

package e2e_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/e2e/harness"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	agentDocumentID = "https://agent.example/client.json"
	agentCallback   = "https://agent.example/callback"
	agentVerifier   = "a-code-verifier-that-is-long-enough-for-the-spec-0123456789"
)

// agentDocuments stands in for the web when the bot looks up who an agent is.
var agentDocuments = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
	status, body := http.StatusNotFound, "{}"
	switch r.URL.String() {
	case agentDocumentID:
		status, body = http.StatusOK, `{"client_id":"`+agentDocumentID+`","client_name":"Tail <b>Agent</b>","redirect_uris":["`+agentCallback+`","http://127.0.0.1/callback"]}`
	case "https://agent.example/other.json":
		status, body = http.StatusOK, `{"client_id":"`+agentDocumentID+`","redirect_uris":["`+agentCallback+`"]}`
	}
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
})}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type agentTokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Scope   string `json:"scope"`
	Error   string `json:"error"`
}

func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// agentBrowser is the person's browser during a sign-in.
func agentBrowser(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar, CheckRedirect: stopRedirect, Timeout: 10 * time.Second}
}

func authorizeQuery(change url.Values) string {
	values := url.Values{
		"response_type": {"code"}, "client_id": {agentDocumentID}, "redirect_uri": {agentCallback},
		"state": {"app state"}, "code_challenge": {challenge(agentVerifier)}, "code_challenge_method": {"S256"},
		"resource": {stack.Origin + "/mcp"},
	}
	for key, value := range change {
		values[key] = value
	}
	return stack.BaseURL + "/oauth/authorize?" + values.Encode()
}

func get(t *testing.T, client *http.Client, target string) (*http.Response, string) {
	t.Helper()
	res, err := client.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, string(body)
}

var requestField = regexp.MustCompile(`name="request" value="([^"]+)"`)

// answerConsent presses a button on the consent page and returns where the browser goes.
func answerConsent(t *testing.T, client *http.Client, page, answer, access string) *url.URL {
	t.Helper()
	match := requestField.FindStringSubmatch(page)
	if match == nil {
		t.Fatalf("no consent form: %s", page)
	}
	form := url.Values{"request": {match[1]}, "answer": {answer}, "access": {access}}
	req, err := http.NewRequest(http.MethodPost, stack.BaseURL+"/oauth/authorize", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", stack.Origin)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	target, err := res.Location()
	if err != nil {
		t.Fatalf("status %d: %v", res.StatusCode, err)
	}
	return target
}

// agentCode signs in through the consent page and Discord, and returns the app's callback.
func agentCode(t *testing.T, change url.Values, access string) url.Values {
	t.Helper()
	browser := agentBrowser(t)
	res, page := get(t, browser, authorizeQuery(change))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("consent status %d: %s", res.StatusCode, page)
	}
	discord := answerConsent(t, browser, page, "allow", access)
	if discord.Host != "discord.com" {
		t.Fatalf("consent went to %s", discord)
	}
	res, _ = get(t, browser, stack.BaseURL+"/auth/discord/callback?code=discord&state="+url.QueryEscape(discord.Query().Get("state")))
	back, err := res.Location()
	if err != nil {
		t.Fatalf("callback status %d: %v", res.StatusCode, err)
	}
	for _, cookie := range res.Cookies() {
		if cookie.Name == "sb_session" {
			t.Fatal("connecting an agent should not sign the browser in to the dashboard")
		}
	}
	return back.Query()
}

func agentToken(t *testing.T, form url.Values) (int, agentTokens) {
	t.Helper()
	res, err := http.PostForm(stack.BaseURL+"/oauth/token", form)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out agentTokens
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, out
}

func codeForm(code string) url.Values {
	return url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "client_id": {agentDocumentID},
		"redirect_uri": {agentCallback}, "code_verifier": {agentVerifier}, "resource": {stack.Origin + "/mcp"},
	}
}

func refreshForm(token string) url.Values {
	return url.Values{"grant_type": {"refresh_token"}, "refresh_token": {token}, "client_id": {agentDocumentID}}
}

func connectAgent(t *testing.T, g *harness.Guild, guest bool, access string) agentTokens {
	t.Helper()
	defer stack.DiscordAnswers(g, guest)()
	status, tokens := agentToken(t, codeForm(agentCode(t, nil, access).Get("code")))
	if status != http.StatusOK || tokens.Access == "" || tokens.Refresh == "" {
		t.Fatalf("token status %d: %+v", status, tokens)
	}
	return tokens
}

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

// agentSession opens an MCP session with the protocol's own client.
func agentSession(t *testing.T, token string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "e2e", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: stack.BaseURL + "/mcp", HTTPClient: &http.Client{Transport: bearer(token), Timeout: 20 * time.Second},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func tool(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(res.Content) != 1 {
		t.Fatalf("%s: %d content blocks", name, len(res.Content))
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("%s: content %T", name, res.Content[0])
	}
	return text.Text, !res.IsError
}

func toolOK(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	text, ok := tool(t, session, name, args)
	if !ok {
		t.Fatalf("%s: %s", name, text)
	}
	return asMap(t, []byte(text))
}

func toolRefused(t *testing.T, session *mcp.ClientSession, name string, args map[string]any, want string) {
	t.Helper()
	text, ok := tool(t, session, name, args)
	if ok || !strings.Contains(text, want) {
		t.Fatalf("%s: ok %v, got %q, want a refusal with %q", name, ok, text, want)
	}
}

func toolNames(t *testing.T, session *mcp.ClientSession) []string {
	t.Helper()
	list, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, item := range list.Tools {
		if item.Title == "" || item.Description == "" || item.Annotations == nil {
			t.Errorf("%s needs a title, a description, and annotations", item.Name)
		}
		names = append(names, item.Name)
	}
	return names
}

func TestAgentDiscovery(t *testing.T) {
	for _, header := range []string{"", "Bearer nope", "Basic abc"} {
		req, err := http.NewRequest(http.MethodPost, stack.BaseURL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		// A dashboard session is not a way in.
		req.AddCookie(&http.Cookie{Name: "sb_session", Value: stack.Cookie})
		res := do(t, req)
		res.Body.Close()
		want := `resource_metadata="` + stack.Origin + `/.well-known/oauth-protected-resource/mcp"`
		if got := res.Header.Get("WWW-Authenticate"); res.StatusCode != http.StatusUnauthorized || !strings.Contains(got, want) {
			t.Fatalf("%q: status %d, challenge %q", header, res.StatusCode, got)
		}
	}
	status, body := call(t, http.MethodGet, "/.well-known/oauth-protected-resource/mcp", nil, "")
	must(t, status, body, http.StatusOK)
	resource := asMap(t, body)
	if resource["resource"] != stack.Origin+"/mcp" {
		t.Fatalf("resource %v", resource["resource"])
	}
	status, body = call(t, http.MethodGet, "/.well-known/oauth-authorization-server", nil, "")
	must(t, status, body, http.StatusOK)
	server := asMap(t, body)
	if server["issuer"] != stack.Origin || server["client_id_metadata_document_supported"] != true {
		t.Fatalf("server metadata %s", body)
	}
}

func TestAgentConsent(t *testing.T) {
	browser := agentBrowser(t)
	res, page := get(t, browser, authorizeQuery(nil))
	if res.StatusCode != http.StatusOK || !strings.Contains(page, "agent.example") || strings.Contains(page, "<b>Agent") {
		t.Fatalf("status %d, page %s", res.StatusCode, page)
	}
	back := answerConsent(t, browser, page, "deny", "")
	if q := back.Query(); !strings.HasPrefix(back.String(), agentCallback) || q.Get("error") != "access_denied" ||
		q.Get("state") != "app state" || q.Get("iss") != stack.Origin {
		t.Fatalf("deny went to %s", back)
	}

	for name, change := range map[string]url.Values{
		"another callback":     {"redirect_uri": {"https://evil.example/callback"}},
		"a path under it":      {"redirect_uri": {agentCallback + "/more"}},
		"no PKCE":              {"code_challenge": {""}},
		"plain PKCE":           {"code_challenge_method": {"plain"}},
		"another server":       {"resource": {"https://other.example/mcp"}},
		"unknown client":       {"client_id": {"https://agent.example/missing.json"}},
		"someone else's id":    {"client_id": {"https://agent.example/other.json"}},
		"made-up registration": {"client_id": {"sbc_nope"}},
	} {
		res, page := get(t, agentBrowser(t), authorizeQuery(change))
		if res.StatusCode != http.StatusBadRequest || res.Header.Get("Location") != "" || requestField.MatchString(page) {
			t.Errorf("%s: status %d, page %s", name, res.StatusCode, page)
		}
	}

	// Another site cannot press the button, and another browser cannot use the request.
	_, page = get(t, browser, authorizeQuery(nil))
	form := url.Values{"request": {requestField.FindStringSubmatch(page)[1]}, "answer": {"allow"}, "access": {"write"}}
	for name, try := range map[string]struct {
		client *http.Client
		origin string
		want   int
	}{
		"cross-site":      {browser, "https://evil.example", http.StatusForbidden},
		"another browser": {agentBrowser(t), stack.Origin, http.StatusBadRequest},
	} {
		req, err := http.NewRequest(http.MethodPost, stack.BaseURL+"/oauth/authorize", strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", try.origin)
		res, err := try.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != try.want {
			t.Errorf("%s: status %d", name, res.StatusCode)
		}
	}
}

func TestAgentRegistration(t *testing.T) {
	g := newGuild(t)
	status, body := call(t, http.MethodPost, "/oauth/register", map[string]any{
		"client_name": "Desk Agent", "redirect_uris": []string{"http://localhost/callback"},
	}, "")
	must(t, status, body, http.StatusCreated)
	id, _ := asMap(t, body)["client_id"].(string)
	callback := "http://localhost:51234/callback"
	defer stack.DiscordAnswers(g, false)()
	answer := agentCode(t, url.Values{"client_id": {id}, "redirect_uri": {callback}, "scope": {"settings:read"}}, "write")
	form := codeForm(answer.Get("code"))
	form.Set("client_id", id)
	form.Set("redirect_uri", callback)
	status, tokens := agentToken(t, form)
	// The app asked to view only, so the person cannot hand it more by accident.
	if status != http.StatusOK || tokens.Scope != "settings:read" {
		t.Fatalf("status %d, tokens %+v", status, tokens)
	}

	status, body = call(t, http.MethodPost, "/oauth/register", map[string]any{"redirect_uris": []string{"http://agent.example/callback"}}, "")
	must(t, status, body, http.StatusBadRequest)
}

func TestAgentTokens(t *testing.T) {
	g := newGuild(t)
	ctx := context.Background()
	restore := stack.DiscordAnswers(g, false)
	wrong := codeForm(agentCode(t, nil, "write").Get("code"))
	wrong.Set("code_verifier", "not the verifier")
	code := agentCode(t, nil, "write").Get("code")
	restore()
	if status, got := agentToken(t, wrong); status != http.StatusBadRequest || got.Error != "invalid_grant" {
		t.Fatalf("wrong verifier: status %d, %+v", status, got)
	}
	status, first := agentToken(t, codeForm(code))
	if status != http.StatusOK || first.Scope != "settings:read settings:write" {
		t.Fatalf("status %d, %+v", status, first)
	}
	agentSession(t, first.Access)
	// Using a code again could mean it was stolen, so the connection it made ends.
	if status, got := agentToken(t, codeForm(code)); status != http.StatusBadRequest || got.Error != "invalid_grant" {
		t.Fatalf("code twice: status %d, %+v", status, got)
	}
	agentUnauthorized(t, first.Access)

	first = connectAgent(t, g, false, "write")
	other := refreshForm(first.Refresh)
	other.Set("client_id", "https://agent.example/other.json")
	if status, _ := agentToken(t, other); status != http.StatusBadRequest {
		t.Fatalf("another client refreshed: status %d", status)
	}
	if err := stack.ExpireAgentAccess(ctx); err != nil {
		t.Fatal(err)
	}
	agentUnauthorized(t, first.Access)
	status, second := agentToken(t, refreshForm(first.Refresh))
	if status != http.StatusOK || second.Refresh == first.Refresh {
		t.Fatalf("refresh: status %d, %+v", status, second)
	}
	// An app that never got the answer may ask again right away.
	status, third := agentToken(t, refreshForm(first.Refresh))
	if status != http.StatusOK {
		t.Fatalf("repeat refresh: status %d, %+v", status, third)
	}
	agentSession(t, third.Access)
	if err := stack.ExpireAgentRefresh(ctx); err != nil {
		t.Fatal(err)
	}
	if status, got := agentToken(t, refreshForm(first.Refresh)); status != http.StatusBadRequest || got.Error != "invalid_grant" {
		t.Fatalf("old refresh token: status %d, %+v", status, got)
	}
	agentUnauthorized(t, third.Access)

	last := connectAgent(t, g, false, "write")
	res, err := http.PostForm(stack.BaseURL+"/oauth/revoke", url.Values{"token": {last.Refresh}, "client_id": {agentDocumentID}})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	agentUnauthorized(t, last.Access)
}

func agentUnauthorized(t *testing.T, token string) {
	t.Helper()
	req := request(t, http.MethodPost, "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, "")
	req.Header.Set("Authorization", "Bearer "+token)
	res := do(t, req)
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", res.StatusCode)
	}
}

func TestAgentAccess(t *testing.T) {
	g, other := newGuild(t), newGuild(t)
	writer := agentSession(t, connectAgent(t, g, false, "write").Access)
	viewer := agentSession(t, connectAgent(t, g, false, "read").Access)
	guest := agentSession(t, connectAgent(t, g, true, "write").Access)

	if names := toolNames(t, writer); !slices.Contains(names, "update_welcome") || !slices.Contains(names, "list_servers") {
		t.Fatalf("writer tools %v", names)
	}
	names := toolNames(t, viewer)
	for _, name := range names {
		if !strings.HasPrefix(name, "get_") && !strings.HasPrefix(name, "list_") && name != "test_command" && name != "check_setup" {
			t.Errorf("a view-only agent has %s", name)
		}
	}
	if _, err := viewer.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "update_welcome", Arguments: map[string]any{"serverId": g.ID, "welcomeEnabled": true},
	}); err == nil {
		t.Fatal("a view-only agent changed a setting")
	}

	servers, ok := tool(t, writer, "list_servers", nil)
	if !ok || !strings.Contains(servers, g.ID) || strings.Contains(servers, other.ID) {
		t.Fatalf("servers %s", servers)
	}
	for _, id := range []string{other.ID, "123456789012345678"} {
		if text, ok := tool(t, writer, "get_server_overview", map[string]any{"serverId": id}); ok {
			t.Fatalf("read another server: %s", text)
		}
	}
	toolRefused(t, writer, "get_server_overview", map[string]any{"serverId": "../me"}, "serverId")
	for _, args := range []map[string]any{{"serverId": g.ID}, {"serverId": g.ID, "feature": "levels", "enabled": true}} {
		name := "get_server_overview"
		if len(args) > 1 {
			name = "set_feature_enabled"
		}
		if text, ok := tool(t, guest, name, args); ok {
			t.Fatalf("a member without access used %s: %s", name, text)
		}
	}

	status, body := call(t, http.MethodGet, "/api/agents", nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	var page struct {
		URL    string `json:"url"`
		Agents []struct {
			ID         int64  `json:"id"`
			ClientName string `json:"clientName"`
			CanWrite   bool   `json:"canWrite"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		t.Fatal(err)
	}
	if page.URL != stack.Origin+"/mcp" || len(page.Agents) < 2 || page.Agents[0].CanWrite || !page.Agents[1].CanWrite {
		t.Fatalf("agents %s", body)
	}
	path := "/api/agents/" + jsonNumber(page.Agents[1].ID)
	status, body = call(t, http.MethodDelete, path, nil, g.GuestCookie)
	must(t, status, body, http.StatusNotFound)
	status, body = call(t, http.MethodDelete, path, nil, g.Cookie)
	must(t, status, body, http.StatusNoContent)
	if _, err := writer.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_servers"}); err == nil {
		t.Fatal("a disconnected agent still works")
	}
	toolOK(t, viewer, "get_server_overview", map[string]any{"serverId": g.ID})
}

func jsonNumber(n int64) string {
	raw, _ := json.Marshal(n)
	return string(raw)
}

// TestAgentTools runs every tool against the real API, so a changed route or field fails here.
func TestAgentTools(t *testing.T) {
	g := newGuild(t)
	session := agentSession(t, connectAgent(t, g, false, "write").Access)
	used := map[string]bool{}
	with := func(args map[string]any) map[string]any {
		if args == nil {
			args = map[string]any{}
		}
		args["serverId"] = g.ID
		return args
	}
	run := func(name string, args map[string]any) map[string]any {
		t.Helper()
		used[name] = true
		return toolOK(t, session, name, with(args))
	}
	refused := func(name string, args map[string]any, want string) {
		t.Helper()
		toolRefused(t, session, name, with(args), want)
	}
	settings := func(feature string) map[string]any {
		t.Helper()
		return run("get_settings", map[string]any{"feature": feature})
	}
	list := func(from map[string]any, key string) []map[string]any {
		t.Helper()
		items, ok := from[key].([]any)
		if !ok {
			t.Fatalf("no %s in %v", key, from)
		}
		var out []map[string]any
		for _, item := range items {
			out = append(out, item.(map[string]any))
		}
		return out
	}
	expect := func(from map[string]any, want map[string]any) {
		t.Helper()
		for key, value := range want {
			got, _ := json.Marshal(from[key])
			expected, _ := json.Marshal(value)
			if string(got) != string(expected) {
				t.Errorf("%s is %s, want %s", key, got, expected)
			}
		}
	}
	on := func(feature string, enabled bool) {
		t.Helper()
		run("set_feature_enabled", map[string]any{"feature": feature, "enabled": enabled})
		if got := run("get_server_overview", nil)["featuresOn"].(map[string]any)[feature]; got != enabled {
			t.Fatalf("%s is %v, want %v", feature, got, enabled)
		}
	}

	used["list_servers"] = true
	if text, ok := tool(t, session, "list_servers", nil); !ok || !strings.Contains(text, g.ID) {
		t.Fatalf("servers %s", text)
	}
	channels := run("list_channels_and_roles", nil)
	if len(list(channels, "channels")) == 0 || len(list(channels, "roles")) == 0 {
		t.Fatalf("channels %v", channels)
	}
	refused("get_settings", map[string]any{"feature": "secrets"}, "Choose one of these features")

	logs, _ := run("create_channel", map[string]any{"name": "agent logs", "purpose": "logging"})["id"].(string)
	review, _ := run("create_channel", map[string]any{"name": "agent review", "purpose": "confession-review"})["id"].(string)
	category, _ := run("create_channel", map[string]any{"name": "Agent tickets", "purpose": "ticket-category"})["id"].(string)
	role, _ := run("create_role", map[string]any{"name": "Agent role"})["id"].(string)
	if logs == "" || review == "" || category == "" || role == "" {
		t.Fatalf("created %q %q %q %q", logs, review, category, role)
	}

	// Every update keeps what the call leaves out.
	run("update_welcome", map[string]any{"welcomeChannelId": g.GeneralChannelID, "welcomeMessage": "Hi {user}, welcome to <{server}>", "leaveMessage": "Bye {username}", "leaveChannelId": logs})
	run("update_welcome", map[string]any{"welcomeEnabled": true, "leaveChannelId": ""})
	expect(settings("welcome"), map[string]any{
		"welcomeEnabled": true, "welcomeChannelId": g.GeneralChannelID, "welcomeMessage": "Hi {user}, welcome to <{server}>",
		"leaveMessage": "Bye {username}", "leaveChannelId": "",
	})
	run("update_general_settings", map[string]any{"prefix": "?", "modLogChannelId": logs})
	expect(settings("general"), map[string]any{"prefix": "?", "modLogChannelId": logs})
	expect(settings("welcome"), map[string]any{"welcomeEnabled": true})
	on("welcome", false)

	run("update_automod", map[string]any{"enabled": true, "blockInvites": true, "badWords": []string{"acornless"}, "action": "warn", "ignoredRoleIds": []string{g.ModRoleID}})
	run("update_automod", map[string]any{"mentionLimit": 5})
	expect(settings("automod"), map[string]any{
		"enabled": true, "blockInvites": true, "badWords": []string{"acornless"}, "action": "warn", "mentionLimit": 5, "ignoredRoleIds": []string{g.ModRoleID},
	})
	refused("update_automod", map[string]any{"mentionLimit": 500}, "limits")
	on("automod", false)

	run("update_logging", map[string]any{"channelId": logs, "memberBan": true, "enabled": true})
	run("update_logging", map[string]any{"memberJoin": true})
	expect(settings("logging"), map[string]any{"enabled": true, "channelId": logs, "memberBan": true, "memberJoin": true})

	run("update_starboard", map[string]any{"channelId": g.AnnounceChannelID, "threshold": 4, "enabled": true})
	run("update_starboard", map[string]any{"selfStar": true})
	expect(settings("starboard"), map[string]any{"enabled": true, "threshold": 4, "selfStar": true, "channelId": g.AnnounceChannelID})

	run("update_levels", map[string]any{"enabled": true, "rewards": []map[string]any{{"level": 5, "roleId": role}}})
	run("update_levels", map[string]any{"xpMin": 20, "xpMax": 40})
	expect(settings("levels"), map[string]any{"enabled": true, "xpMin": 20, "xpMax": 40, "rewards": []map[string]any{{"level": 5, "roleId": role}}})

	run("update_birthdays", map[string]any{"channelId": g.GeneralChannelID, "timezone": "America/Vancouver", "enabled": true})
	run("update_birthdays", map[string]any{"message": "Cake for {user}"})
	expect(settings("birthdays"), map[string]any{"enabled": true, "timezone": "America/Vancouver", "message": "Cake for {user}"})

	run("update_release_notes", map[string]any{"channelId": g.AnnounceChannelID, "enabled": true})
	run("update_release_notes", map[string]any{"roleId": role})
	expect(settings("release_notes"), map[string]any{"enabled": true, "channelId": g.AnnounceChannelID, "roleId": role})
	on("release_notes", false)

	run("update_channel_locks", map[string]any{"enabled": true, "archiveCategoryId": g.GeneralChannelID})
	run("update_channel_locks", map[string]any{"allowedRoleIds": []string{role}})
	expect(settings("channel_locks"), map[string]any{"enabled": true, "archiveCategoryId": g.GeneralChannelID, "allowedRoleIds": []string{role}})
	on("channel_locks", false)

	mutedRole, _ := run("create_role", map[string]any{"name": "Agent muted"})["id"].(string)
	run("update_mutes", map[string]any{"roleId": mutedRole})
	run("update_mutes", map[string]any{"enabled": true})
	expect(settings("mutes"), map[string]any{"enabled": true, "roleId": mutedRole})
	on("mutes", false)

	run("update_introductions", map[string]any{"enabled": true, "channelId": g.GeneralChannelID, "template": `**Name:** {{ "Name" | ask: "name" }}`})
	on("introductions", false)
	expect(settings("introductions"), map[string]any{"channelId": g.GeneralChannelID, "template": `**Name:** {{ "Name" | ask: "name" }}`})

	kind := map[string]any{"name": "Help", "purpose": "Questions", "enabled": true, "categoryId": category, "supportRoleId": g.ModRoleID, "logChannelId": logs}
	run("update_tickets", map[string]any{"enabled": true, "panelChannelId": g.GeneralChannelID, "panelTitle": "Need help?", "panelBody": "Open a ticket.", "channels": []map[string]any{kind}})
	saved := list(settings("tickets"), "channels")
	run("update_tickets", map[string]any{"panelTitle": "Ask us"})
	tickets := settings("tickets")
	expect(tickets, map[string]any{"enabled": true, "panelTitle": "Ask us", "panelBody": "Open a ticket."})
	if again := list(tickets, "channels"); len(again) != 1 || again[0]["id"] != saved[0]["id"] {
		t.Fatalf("ticket channels %v, were %v", again, saved)
	}
	run("post_ticket_panel", nil)

	run("update_server_application", map[string]any{"active": true, "questions": []string{"Why join?"}, "reviewChannelId": review})
	run("update_server_application", map[string]any{"minAge": 16})
	expect(settings("server_application"), map[string]any{"active": true, "minAge": 16, "questions": []string{"Why join?"}})
	run("post_application_message", map[string]any{"channelId": g.GeneralChannelID})

	on("confessions", true)
	run("save_confession_room", map[string]any{"name": "Secrets", "reviewChannelId": review, "channelId": g.GeneralChannelID})
	room := list(settings("confessions"), "rooms")[0]
	run("save_confession_room", map[string]any{"id": room["id"], "name": "Whispers"})
	room = list(settings("confessions"), "rooms")[0]
	expect(room, map[string]any{"name": "Whispers", "reviewChannelId": review, "channelId": g.GeneralChannelID})
	refused("save_confession_room", map[string]any{"id": 999999, "name": "Nope"}, "Nothing is saved")
	run("delete_confession_room", map[string]any{"id": room["id"]})

	on("reaction_roles", true)
	run("save_reaction_role_set", map[string]any{"channelId": g.GeneralChannelID, "body": "Pick a role"})
	set := list(settings("reaction_roles"), "sets")[0]
	run("add_reaction_role", map[string]any{"setId": set["id"], "emoji": "🐿️", "roleId": role})
	run("save_reaction_role_set", map[string]any{"id": set["id"], "body": "Pick your role"})
	set = list(settings("reaction_roles"), "sets")[0]
	expect(set, map[string]any{"body": "Pick your role", "channelId": g.GeneralChannelID})
	run("remove_reaction_role", map[string]any{"setId": set["id"], "id": list(set, "roles")[0]["id"]})
	run("delete_reaction_role_set", map[string]any{"id": set["id"]})

	on("timed_purge", true)
	run("save_timed_purge", map[string]any{"channelId": logs, "kind": "schedule", "every": "24h"})
	run("remove_timed_purge", map[string]any{"channelId": logs, "kind": "schedule"})
	run("save_timed_purge", map[string]any{"channelId": logs, "kind": "schedule", "cron": "0 5 * * *"})
	run("remove_timed_purge", map[string]any{"channelId": logs, "kind": "schedule"})
	for _, kind := range []string{"lifetime", "self_destruct"} {
		run("save_timed_purge", map[string]any{"channelId": logs, "kind": kind, "every": "7d"})
		run("remove_timed_purge", map[string]any{"channelId": logs, "kind": kind})
	}
	refused("save_timed_purge", map[string]any{"channelId": logs, "kind": "everything", "every": "1h"}, "Choose schedule")
	settings("timed_purge")

	on("thread_cleanup", true)
	run("save_thread_cleanup", map[string]any{"channelId": g.GeneralChannelID, "idle": "7d", "action": "archive"})
	settings("thread_cleanup")
	run("check_setup", map[string]any{"feature": "thread_cleanup"})
	run("remove_thread_cleanup", map[string]any{"channelId": g.GeneralChannelID})

	used["get_command_guide"] = true
	if guide := toolOK(t, session, "get_command_guide", nil)["guide"].(string); !strings.Contains(guide, "Lua") || strings.Contains(guide, "# How to answer") {
		t.Fatalf("guide %.200s", guide)
	}
	script := `return "acorn"`
	if got := run("test_command", map[string]any{"script": script})["run"].(map[string]any)["ok"]; got != true {
		t.Fatalf("test_command ok is %v", got)
	}
	run("save_command", map[string]any{"name": "nut", "script": script, "roleIds": []string{role}})
	run("save_command", map[string]any{"name": "nut", "script": `return "two acorns"`})
	expect(run("get_command", map[string]any{"name": "nut"}), map[string]any{"script": `return "two acorns"`, "roleIds": []string{role}})
	if commands := list(settings("commands"), "commands"); len(commands) != 1 || commands[0]["name"] != "nut" {
		t.Fatalf("commands %v", commands)
	}
	run("delete_command", map[string]any{"name": "nut"})
	refused("get_command", map[string]any{"name": "nut"}, "Unknown command")

	on("announcements", true)
	later := time.Now().Add(48 * time.Hour).Format(time.RFC3339)
	run("post_announcement", map[string]any{"channelId": g.AnnounceChannelID, "title": "Later", "body": "Soon", "scheduledAt": later})
	run("post_announcement", map[string]any{"channelId": g.AnnounceChannelID, "title": "Now", "body": "Hello"})
	run("save_announcement_template", map[string]any{"name": "News", "title": "{{ server }} news", "body": "Hello"})
	announcements := settings("announcements")
	for _, item := range list(announcements, "announcements") {
		if item["title"] == "Later" {
			run("delete_scheduled_announcement", map[string]any{"id": item["id"]})
		}
	}
	template := list(announcements, "templates")[0]
	run("save_announcement_template", map[string]any{"id": template["id"], "title": "News from {{ server }}"})
	expect(list(settings("announcements"), "templates")[0], map[string]any{"name": "News", "title": "News from {{ server }}", "body": "Hello"})
	run("delete_announcement_template", map[string]any{"id": template["id"]})

	for _, name := range toolNames(t, session) {
		if !used[name] {
			t.Errorf("%s is not covered here", name)
		}
	}
}

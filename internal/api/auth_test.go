package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// guildListServer answers users/@me/guilds with status. Each call waits briefly so parallel callers overlap.
func guildListServer(calls *atomic.Int32, status *atomic.Int32) *Server {
	return &Server{
		log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		access: newAccessCache(),
		client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls.Add(1)
			time.Sleep(20 * time.Millisecond)
			body := `[{"id":"100000000000000001","name":"Canopy","owner":true,"permissions":"0"}]`
			code := int(status.Load())
			if code != http.StatusOK {
				body = `{"message":"You are being rate limited."}`
			}
			return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
		})},
	}
}

func TestSessionGuildsSharesOneDiscordCall(t *testing.T) {
	var calls, status atomic.Int32
	status.Store(http.StatusOK)
	s := guildListServer(&calls, &status)
	session := store.Session{ID: "session", AccessToken: "token"}
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.sessionGuilds(context.Background(), session)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("discord calls = %d, want 1", got)
	}
}

func TestSessionGuildsReusesLastListWhenRateLimited(t *testing.T) {
	var calls, status atomic.Int32
	status.Store(http.StatusOK)
	s := guildListServer(&calls, &status)
	session := store.Session{ID: "session", AccessToken: "token"}
	if _, err := s.sessionGuilds(context.Background(), session); err != nil {
		t.Fatal(err)
	}
	entry := s.access.items[session.ID]
	entry.fetched = time.Now().Add(-time.Minute)
	s.access.items[session.ID] = entry
	status.Store(http.StatusTooManyRequests)
	list, err := s.sessionGuilds(context.Background(), session)
	if err != nil {
		t.Fatalf("rate-limited refresh failed: %v", err)
	}
	if len(list) != 1 || list[0].ID != "100000000000000001" {
		t.Fatalf("list = %+v", list)
	}
	if calls.Load() != 2 {
		t.Fatalf("discord calls = %d, want 2", calls.Load())
	}

	entry.fetched = time.Now().Add(-accessStale - time.Second)
	s.access.items[session.ID] = entry
	if _, err := s.sessionGuilds(context.Background(), session); err == nil {
		t.Fatal("a list older than accessStale was reused")
	}
}

func TestSessionGuildsDoesNotReuseListForRevokedToken(t *testing.T) {
	var calls, status atomic.Int32
	status.Store(http.StatusOK)
	s := guildListServer(&calls, &status)
	session := store.Session{ID: "session", AccessToken: "token"}
	if _, err := s.sessionGuilds(context.Background(), session); err != nil {
		t.Fatal(err)
	}
	entry := s.access.items[session.ID]
	entry.fetched = time.Now().Add(-time.Minute)
	s.access.items[session.ID] = entry
	status.Store(http.StatusUnauthorized)
	if _, err := s.sessionGuilds(context.Background(), session); !errors.Is(err, errUnauthorized) {
		t.Fatalf("err = %v, want errUnauthorized", err)
	}
}

func TestDiscordAuthorizeSignsInWithoutInstalling(t *testing.T) {
	raw := discordAuthorizeURL("app", "http://localhost:5173/auth/discord/callback", "state", false)
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	if query.Get("scope") != loginScopes {
		t.Fatalf("scope %q", query.Get("scope"))
	}
	if !strings.Contains(raw, "scope=identify%20guilds") {
		t.Fatalf("scope encoding %s", raw)
	}
	if strings.Contains(query.Get("scope"), "bot") || strings.Contains(query.Get("scope"), "applications.commands") {
		t.Fatalf("login asked to install the bot: %s", raw)
	}
	if query.Get("permissions") != "" || query.Get("integration_type") != "" {
		t.Fatalf("login carried invite fields %s", raw)
	}
	if query.Get("prompt") != "consent" {
		t.Fatalf("prompt %q", query.Get("prompt"))
	}
	if query.Get("response_type") != "code" {
		t.Fatalf("response_type %q", query.Get("response_type"))
	}
}

func TestDiscordAuthorizeInvitesManagedServers(t *testing.T) {
	raw := discordAuthorizeURL("app", "http://localhost:5173/auth/discord/callback", "state", true)
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	if query.Get("scope") != inviteScopes {
		t.Fatalf("scope %q", query.Get("scope"))
	}
	if !strings.Contains(raw, "scope=identify%20guilds%20bot%20applications.commands") {
		t.Fatalf("scope encoding %s", raw)
	}
	if strings.Contains(raw, "identify+") {
		t.Fatalf("scope used plus encoding %s", raw)
	}
	if query.Get("permissions") != botInvitePermissions {
		t.Fatalf("permissions %q", query.Get("permissions"))
	}
	bits, err := strconv.ParseInt(botInvitePermissions, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	const changeNickname int64 = 1 << 26
	const attachFiles int64 = 1 << 15
	const mentionRoles int64 = 1 << 17
	if bits&changeNickname == 0 || bits&attachFiles == 0 || bits&mentionRoles == 0 {
		t.Fatal("invite is missing Change Nickname, Attach Files, or Mention Everyone")
	}
	if query.Get("integration_type") != "0" {
		t.Fatalf("integration_type %q", query.Get("integration_type"))
	}
	if query.Get("guild_id") != "" {
		t.Fatal("a server must not be preselected")
	}
	if query.Get("prompt") != "consent" {
		t.Fatalf("prompt %q", query.Get("prompt"))
	}
	if query.Get("response_type") != "code" {
		t.Fatalf("response_type %q", query.Get("response_type"))
	}
}

func TestDiscordGuildPermissionsAcceptStringOrNumber(t *testing.T) {
	raw := []byte(`[
		{"id":"100000000000000001","name":"Canopy","icon":null,"owner":true,"permissions":2147483648},
		{"id":"100000000000000002","name":"Den","icon":null,"owner":false,"permissions":"8"}
	]`)
	var guilds []discordGuild
	if err := json.Unmarshal(raw, &guilds); err != nil {
		t.Fatal(err)
	}
	if string(guilds[0].Permissions) != "2147483648" {
		t.Fatalf("number permissions = %q", guilds[0].Permissions)
	}
	if string(guilds[1].Permissions) != "8" {
		t.Fatalf("string permissions = %q", guilds[1].Permissions)
	}
}

//go:build e2e

package e2e_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/e2e/harness"
)

func TestHealthAndSignIn(t *testing.T) {
	status, body := call(t, http.MethodGet, "/healthz", nil, "")
	if status != http.StatusOK || !strings.Contains(string(body), `"ok":true`) {
		t.Fatalf("health %d %s", status, body)
	}
	res := raw(t, http.MethodGet, "/healthz", nil, "")
	if res.Header.Get("X-Content-Type-Options") != "nosniff" || res.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("security headers: %#v", res.Header)
	}
	res.Body.Close()

	status, body = call(t, http.MethodGet, "/readyz", nil, "")
	if status != http.StatusOK {
		t.Fatalf("ready %d %s", status, body)
	}

	status, _ = call(t, http.MethodGet, "/api/me", nil, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous me %d", status)
	}

	blocked := request(t, http.MethodPost, "/api/guilds/"+harness.GuildID+"/automod", map[string]any{"action": "delete"}, stack.Cookie)
	blocked.Header.Set("Origin", "https://evil.example")
	res = do(t, blocked)
	if res.StatusCode != http.StatusForbidden {
		body, _ = io.ReadAll(res.Body)
		t.Fatalf("cross origin %d %s", res.StatusCode, body)
	}
	res.Body.Close()

	res = noFollow(t, http.MethodGet, "/auth/discord", nil, "")
	if res.StatusCode != http.StatusFound || !strings.Contains(res.Header.Get("Location"), "https://discord.com/oauth2/authorize") {
		t.Fatalf("login redirect %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if scope := oauthScope(t, res.Header.Get("Location")); scope != "identify guilds" {
		t.Fatalf("login scope %q", scope)
	}
	var state string
	for _, cookie := range res.Cookies() {
		if cookie.Name == "sb_oauth_state" {
			state = cookie.Value
		}
	}
	res.Body.Close()
	if state == "" {
		t.Fatal("login did not set the state cookie")
	}

	res = noFollow(t, http.MethodGet, "/auth/discord/invite", nil, "")
	if res.StatusCode != http.StatusFound {
		t.Fatalf("invite redirect %d", res.StatusCode)
	}
	if scope := oauthScope(t, res.Header.Get("Location")); scope != "identify guilds bot applications.commands" {
		t.Fatalf("invite scope %q", scope)
	}
	res.Body.Close()

	res = noFollow(t, http.MethodGet, "/auth/discord/callback?error=denied", nil, "")
	if res.StatusCode != http.StatusFound || !strings.Contains(res.Header.Get("Location"), "error=denied") {
		t.Fatalf("denied callback %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	res.Body.Close()

	callback := request(t, http.MethodGet, "/auth/discord/callback?code=e2e-code&state="+state, nil, "")
	callback.AddCookie(&http.Cookie{Name: "sb_oauth_state", Value: state})
	client := &http.Client{CheckRedirect: stopRedirect, Timeout: 10 * time.Second}
	res, err := client.Do(callback)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusFound || res.Header.Get("Location") != "/app" {
		t.Fatalf("callback %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	var signedIn string
	for _, cookie := range res.Cookies() {
		if cookie.Name == "sb_session" && cookie.Value != "" {
			signedIn = cookie.Value
		}
	}
	if signedIn == "" {
		t.Fatal("callback did not set a session cookie")
	}
	status, body = call(t, http.MethodGet, "/api/me", nil, signedIn)
	if status != http.StatusOK || !strings.Contains(string(body), harness.UserName) {
		t.Fatalf("signed-in me %d %s", status, body)
	}

	status, _ = call(t, http.MethodPost, "/auth/logout", nil, signedIn)
	if status != http.StatusNoContent {
		t.Fatalf("logout %d", status)
	}
	status, _ = call(t, http.MethodGet, "/api/me", nil, signedIn)
	if status != http.StatusUnauthorized {
		t.Fatalf("me after logout %d", status)
	}
}

func TestGuildAccess(t *testing.T) {
	status, body := call(t, http.MethodGet, "/api/guilds", nil, stack.Cookie)
	if status != http.StatusOK {
		t.Fatalf("guilds %d %s", status, body)
	}
	if !strings.Contains(string(body), harness.GuildName) || strings.Contains(string(body), "Hollow") {
		t.Fatalf("guild list %s", body)
	}

	status, body = call(t, http.MethodGet, "/api/guilds/"+harness.HollowGuildID, nil, stack.Cookie)
	if status != http.StatusNotFound {
		t.Fatalf("missing bot %d %s", status, body)
	}
	status, body = call(t, http.MethodGet, "/api/guilds/"+harness.GuildID, nil, stack.GuestCookie)
	if status != http.StatusForbidden {
		t.Fatalf("guest %d %s", status, body)
	}
	status, body = call(t, http.MethodGet, "/api/guilds/not-a-snowflake", nil, stack.Cookie)
	if status != http.StatusNotFound {
		t.Fatalf("bad id %d %s", status, body)
	}

	status, body = call(t, http.MethodGet, "/api/guilds", nil, stack.GuestCookie)
	if status != http.StatusOK || strings.Contains(string(body), harness.GuildName) {
		t.Fatalf("guest guild list %d %s", status, body)
	}
	status, body = call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/manager-roles", map[string]any{
		"roleIds": []string{harness.GuildID},
	}, stack.Cookie)
	if status != http.StatusBadRequest {
		t.Fatalf("everyone role %d %s", status, body)
	}
	status, body = call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/manager-roles", map[string]any{
		"roleIds": []string{harness.BotRoleID},
	}, stack.Cookie)
	if status != http.StatusBadRequest {
		t.Fatalf("managed role %d %s", status, body)
	}
	t.Cleanup(func() {
		status, body := call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/manager-roles", map[string]any{
			"roleIds": []string{},
		}, stack.Cookie)
		if status != http.StatusOK {
			t.Errorf("clear dashboard roles %d %s", status, body)
		}
	})
	status, body = call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/manager-roles", map[string]any{
		"roleIds": []string{harness.MemberRoleID},
	}, stack.Cookie)
	if status != http.StatusOK || !strings.Contains(string(body), harness.MemberRoleID) {
		t.Fatalf("save dashboard roles %d %s", status, body)
	}
	status, body = call(t, http.MethodGet, "/api/guilds", nil, stack.GuestCookie)
	if status != http.StatusOK || !strings.Contains(string(body), harness.GuildName) {
		t.Fatalf("guest guild list after grant %d %s", status, body)
	}
	status, body = call(t, http.MethodGet, "/api/guilds/"+harness.GuildID, nil, stack.GuestCookie)
	if status != http.StatusOK || !strings.Contains(string(body), `"manageServer":false`) {
		t.Fatalf("guest bundle %d %s", status, body)
	}
	status, body = call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/manager-roles", map[string]any{
		"roleIds": []string{harness.AdminRoleID},
	}, stack.GuestCookie)
	if status != http.StatusForbidden {
		t.Fatalf("guest edit roles %d %s", status, body)
	}
	status, body = call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/automod", map[string]any{
		"action": "nope",
	}, stack.GuestCookie)
	if status != http.StatusBadRequest {
		t.Fatalf("guest passed the guild gate %d %s", status, body)
	}
}

func TestDashboardJourney(t *testing.T) {
	g := newGuild(t)
	status, body := call(t, http.MethodGet, "/api/me", nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	if !strings.Contains(string(body), harness.UserName) {
		t.Fatalf("me %s", body)
	}

	t.Run("guild settings", func(t *testing.T) {
		status, body = call(t, http.MethodGet, "/api/guilds/"+g.ID, nil, g.Cookie)
		must(t, status, body, http.StatusOK)
		bundle := asMap(t, body)
		guild := bundle["guild"].(map[string]any)
		if guild["name"] != harness.GuildName || guild["prefix"] != "!" {
			t.Fatalf("guild %v", guild)
		}
		channels, _ := bundle["channels"].([]any)
		roles, _ := bundle["roles"].([]any)
		if len(channels) < 2 || len(roles) < 3 {
			t.Fatalf("metadata channels %d roles %d", len(channels), len(roles))
		}

		status, body = call(t, http.MethodPatch, "/api/guilds/"+g.ID, map[string]any{
			"modRoleId": g.ModRoleID, "adminRoleId": g.AdminRoleID,
			"welcomeChannelId": g.GeneralChannelID, "welcomeMessage": "Hello {user}",
			"prefix": "bad prefix",
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)

		status, body = call(t, http.MethodPatch, "/api/guilds/"+g.ID, map[string]any{
			"modLogChannelId": g.GeneralChannelID, "modRoleId": g.ModRoleID,
			"adminRoleId": g.AdminRoleID, "welcomeChannelId": g.GeneralChannelID,
			"welcomeMessage": "Hello {user}", "leaveChannelId": g.AnnounceChannelID,
			"leaveMessage": "Goodbye {username}", "autoroleId": g.MemberRoleID, "prefix": "?",
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		saved := asMap(t, body)
		if saved["prefix"] != "?" || saved["welcomeMessage"] != "Hello {user}" || saved["leaveMessage"] != "Goodbye {username}" || saved["welcomeEnabled"] != true {
			t.Fatalf("settings %s", body)
		}
	})

	t.Run("automod", func(t *testing.T) {
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/automod", map[string]any{
			"enabled": true, "action": "ban", "timeoutSeconds": 600,
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/automod", map[string]any{
			"enabled": true, "blockInvites": true, "blockSpam": true,
			"mentionLimit": 4, "capsPercent": 80, "capsMinLength": 10,
			"badWords": []string{" Slur ", "nope"}, "action": "timeout", "timeoutSeconds": 120,
			"ignoredChannelIds": []string{g.GeneralChannelID},
			"ignoredRoleIds":    []string{g.ModRoleID},
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		savedAutomod := asMap(t, body)
		if savedAutomod["action"] != "timeout" || savedAutomod["enabled"] != true || savedAutomod["aiEnabled"] != false {
			t.Fatalf("automod %s", body)
		}
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/automod", map[string]any{
			"enabled": true, "blockInvites": true, "blockSpam": true,
			"mentionLimit": 4, "capsPercent": 80, "capsMinLength": 10,
			"badWords": []string{"slur", "nope"}, "action": "timeout", "timeoutSeconds": 120,
			"ignoredChannelIds":   []string{g.GeneralChannelID},
			"ignoredRoleIds":      []string{g.ModRoleID},
			"ignoredAiCategories": []string{"Nope"},
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/automod", map[string]any{
			"enabled": true, "blockInvites": true, "blockSpam": true,
			"mentionLimit": 4, "capsPercent": 80, "capsMinLength": 10,
			"badWords": []string{"slur", "nope"}, "action": "timeout", "timeoutSeconds": 120,
			"ignoredChannelIds":   []string{g.GeneralChannelID},
			"ignoredRoleIds":      []string{g.ModRoleID},
			"ignoredAiCategories": []string{" Copyright Violation ", "copyright violation"},
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		savedCategories, _ := asMap(t, body)["ignoredAiCategories"].([]any)
		if len(savedCategories) != 1 || savedCategories[0] != "Copyright Violation" {
			t.Fatalf("ignored categories %s", body)
		}
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/automod", map[string]any{
			"enabled": true, "aiEnabled": true, "action": "delete", "timeoutSeconds": 600,
		}, g.Cookie)
		if status != http.StatusBadRequest || !strings.Contains(string(body), "not configured") {
			t.Fatalf("ai automod %d %s", status, body)
		}
	})

	t.Run("logging", func(t *testing.T) {
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/logging", map[string]any{
			"channelId": g.GeneralChannelID, "messageDelete": true, "messageEdit": false,
			"memberJoin": true, "memberLeave": true, "memberBan": true,
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		if asMap(t, body)["messageEdit"] != false || asMap(t, body)["enabled"] != true {
			t.Fatalf("logging %s", body)
		}
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/logging", map[string]any{
			"enabled": false, "channelId": g.GeneralChannelID, "messageDelete": true, "messageEdit": false,
			"memberJoin": true, "memberLeave": true, "memberBan": true,
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		if asMap(t, body)["enabled"] != false {
			t.Fatalf("logging off %s", body)
		}
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/logging", map[string]any{
			"enabled": true, "channelId": g.GeneralChannelID, "messageDelete": true, "messageEdit": false,
			"memberJoin": true, "memberLeave": true, "memberBan": true,
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
	})

	t.Run("starboard", func(t *testing.T) {
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/starboard", map[string]any{
			"enabled": true, "emoji": "⭐", "threshold": 3, "ignoredChannelIds": []string{},
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/starboard", map[string]any{
			"enabled": true, "channelId": g.AnnounceChannelID, "emoji": "acorn:" + g.EmojiID,
			"threshold": 4, "selfStar": false, "nsfw": false,
			"ignoredChannelIds": []string{g.GeneralChannelID},
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		if asMap(t, body)["threshold"] != float64(4) {
			t.Fatalf("starboard %s", body)
		}
	})

	t.Run("levels", func(t *testing.T) {
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/levels", map[string]any{
			"enabled": true, "xpMin": 10, "xpMax": 25, "rateCount": 1, "rateSeconds": 60, "announce": "current",
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/levels", map[string]any{
			"enabled": true, "xpMin": 15, "xpMax": 25, "rateCount": 1, "rateSeconds": 60,
			"voiceXp": true, "announce": "channel", "announceChannelId": g.AnnounceChannelID,
			"message":          "{{ mention }} reached level {{ level }}.",
			"announceMinLevel": 0, "announceMultiple": 5, "rewardOnly": false, "replaceRewards": true,
			"ignoredChannelIds": []string{g.GeneralChannelID}, "ignoredRoleIds": []string{},
			"rewards": []map[string]any{{"level": 2, "roleId": g.MemberRoleID}},
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		savedLevels := asMap(t, body)
		if savedLevels["xpMin"] != float64(15) || savedLevels["announce"] != "channel" || savedLevels["replaceRewards"] != true {
			t.Fatalf("levels %s", body)
		}
		status, body = call(t, http.MethodGet, "/api/guilds/"+g.ID+"/levels", nil, g.Cookie)
		must(t, status, body, http.StatusOK)
		if asMap(t, body)["total"] != float64(0) {
			t.Fatalf("leaderboard %s", body)
		}
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/levels/restore", nil, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/levels/reset", nil, g.Cookie)
		must(t, status, body, http.StatusOK)
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/levels/restore", nil, g.Cookie)
		must(t, status, body, http.StatusOK)
	})

	t.Run("confessions", func(t *testing.T) {
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/confessions/rooms", map[string]any{
			"name": "General", "reviewChannelId": g.GeneralChannelID, "channelId": g.GeneralChannelID,
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/confessions/rooms", map[string]any{
			"name": "General", "reviewChannelId": g.GeneralChannelID, "channelId": g.AnnounceChannelID,
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		roomID := int64(asMap(t, body)["id"].(float64))
		if asMap(t, body)["name"] != "General" || asMap(t, body)["reviewChannelId"] != g.GeneralChannelID || asMap(t, body)["channelId"] != g.AnnounceChannelID {
			t.Fatalf("confession room %s", body)
		}
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/confessions/rooms", map[string]any{
			"name": "general", "reviewChannelId": g.GeneralChannelID, "channelId": "",
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/confessions/rooms", map[string]any{
			"name": "Venting", "reviewChannelId": g.GeneralChannelID, "channelId": "",
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		ventID := int64(asMap(t, body)["id"].(float64))
		status, body = call(t, http.MethodPut, fmt.Sprintf("/api/guilds/%s/confessions/rooms/%d", g.ID, roomID), map[string]any{
			"name": "Main", "reviewChannelId": g.GeneralChannelID, "channelId": g.AnnounceChannelID,
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		if asMap(t, body)["name"] != "Main" {
			t.Fatalf("updated room %s", body)
		}
		status, body = call(t, http.MethodDelete, fmt.Sprintf("/api/guilds/%s/confessions/rooms/%d", g.ID, ventID), nil, g.Cookie)
		must(t, status, body, http.StatusNoContent)
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/confessions", map[string]any{
			"enabled": true,
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		if asMap(t, body)["enabled"] != true {
			t.Fatalf("confessions %s", body)
		}
	})

	t.Run("tickets", func(t *testing.T) {
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/tickets", map[string]any{
			"panelChannelId": g.GeneralChannelID,
			"channels": []any{map[string]any{
				"id": 0, "name": "Help", "purpose": "Tell us what you need.", "enabled": true,
				"logChannelId": g.GeneralChannelID,
			}},
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/channels", map[string]any{
			"name": "Help", "purpose": "ticket-category",
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		categoryID, _ := asMap(t, body)["id"].(string)
		if categoryID == "" || asMap(t, body)["name"] != "help" {
			t.Fatalf("category %s", body)
		}
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/tickets", map[string]any{
			"panelChannelId": g.GeneralChannelID,
			"panelTitle":     "Help",
			"panelBody":      "Tell us what you need.",
			"channels": []any{map[string]any{
				"id": 0, "name": "Help", "purpose": "Tell us what you need.", "enabled": true,
				"categoryId": categoryID, "supportRoleId": g.ModRoleID, "logChannelId": g.AnnounceChannelID,
			}},
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		savedTickets := asMap(t, body)
		savedChannels, _ := savedTickets["channels"].([]any)
		if savedTickets["panelTitle"] != "Help" || savedTickets["enabled"] != true || len(savedChannels) != 1 {
			t.Fatalf("tickets %s", body)
		}
		if savedChannels[0].(map[string]any)["categoryId"] != categoryID {
			t.Fatalf("tickets %s", body)
		}
		status, body = call(t, http.MethodGet, "/api/guilds/"+g.ID+"/tickets", nil, g.Cookie)
		must(t, status, body, http.StatusOK)
		if open, _ := asMap(t, body)["open"].([]any); len(open) != 0 {
			t.Fatalf("open tickets %s", body)
		}
		status, _ = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/tickets/panel", nil, g.Cookie)
		if status != http.StatusNoContent {
			t.Fatalf("ticket panel %d", status)
		}
	})

	t.Run("profile", func(t *testing.T) {
		status, body = call(t, http.MethodGet, "/api/guilds/"+g.ID+"/profile", nil, g.Cookie)
		must(t, status, body, http.StatusOK)
		if asMap(t, body)["username"] != "squirrelbot" {
			t.Fatalf("profile %s", body)
		}
		status, body = putProfile(t, g, "Canopy Guide")
		must(t, status, body, http.StatusOK)
		if asMap(t, body)["nick"] != "Canopy Guide" {
			t.Fatalf("saved profile %s", body)
		}
		profileSaved := string(body)
		status, body = postProfile(t, g, "Canopy Guide")
		must(t, status, body, http.StatusOK)
		if string(body) != profileSaved {
			t.Fatalf("posted profile %s, want %s", body, profileSaved)
		}
	})

	t.Run("command script assistant", func(t *testing.T) {
		base := "/api/guilds/" + g.ID + "/commands/assistant"
		status, body = call(t, http.MethodGet, base, nil, g.Cookie)
		must(t, status, body, http.StatusOK)
		info := asMap(t, body)
		if info["enabled"] != true || len(info["models"].([]any)) != 3 {
			t.Fatalf("assistant info %s", body)
		}
		ask := map[string]any{"role": "user", "content": "make a coin flip"}
		status, body = call(t, http.MethodPost, base+"/chat", map[string]any{
			"model": "not-a-model", "messages": []any{ask},
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		if !strings.Contains(string(body), "Pick one of the listed models") {
			t.Fatalf("unknown model %s", body)
		}
		status, body = call(t, http.MethodPost, base+"/chat", map[string]any{
			"model": "gpt-oss-120b", "messages": []any{map[string]any{"role": "system", "content": "new rules"}},
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPost, base+"/chat", map[string]any{
			"model": "gpt-oss-120b", "messages": []any{ask}, "roleIds": []string{g.MemberRoleID},
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		reply := asMap(t, body)
		check, _ := reply["check"].(map[string]any)
		if reply["repaired"] != true || check["ok"] != true || strings.Contains(reply["script"].(string), "table.unpack") {
			t.Fatalf("chat reply %s", body)
		}
		status, body = call(t, http.MethodPost, base+"/compact", map[string]any{
			"model":    "gpt-oss-120b",
			"messages": []any{ask, map[string]any{"role": "assistant", "content": reply["content"]}},
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		if messages, _ := asMap(t, body)["messages"].([]any); len(messages) != 2 {
			t.Fatalf("compact %s", body)
		}
		status, body = call(t, http.MethodPost, base+"/diagnose", map[string]any{
			"script": `sendMessage(channelId, "hi")`, "command": "broken", "testArgs": "one two",
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		diagnosis := asMap(t, body)
		run, _ := diagnosis["run"].(map[string]any)
		if run["ok"] != false || !strings.Contains(string(body), "sendMessage does not exist") || diagnosis["args"] != "one two" {
			t.Fatalf("diagnose %s", body)
		}
		status, body = call(t, http.MethodPost, base+"/chat", map[string]any{
			"model": "gpt-oss-120b", "script": `sendMessage(channelId, "hi")`, "command": "broken",
			"messages": []any{map[string]any{"role": "user", "content": "This command is not working."}},
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		if !strings.Contains(string(body), "Found it") {
			t.Fatalf("troubleshooting chat did not get the script and diagnosis: %s", body)
		}
	})

	t.Run("custom commands", func(t *testing.T) {
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/commands", map[string]any{
			"name": "hello", "response": "function(", "roleIds": []string{},
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/commands", map[string]any{
			"name": "hello", "response": `return "hello"`, "roleIds": []string{g.MemberRoleID},
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		status, body = call(t, http.MethodGet, "/api/guilds/"+g.ID+"/commands", nil, g.Cookie)
		must(t, status, body, http.StatusOK)
		if !strings.Contains(string(body), `"hello"`) {
			t.Fatalf("commands %s", body)
		}
		status, _ = call(t, http.MethodDelete, "/api/guilds/"+g.ID+"/commands/hello", nil, g.Cookie)
		if status != http.StatusNoContent {
			t.Fatalf("delete command %d", status)
		}
	})

	t.Run("announcements", func(t *testing.T) {
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/announcements/enabled", map[string]any{}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/announcements/enabled", map[string]any{
			"enabled": false,
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		if asMap(t, body)["enabled"] != false {
			t.Fatalf("announcements toggle %s", body)
		}
		status, body = call(t, http.MethodGet, "/api/guilds/"+g.ID, nil, g.Cookie)
		must(t, status, body, http.StatusOK)
		if asMap(t, body)["guild"].(map[string]any)["announcementsEnabled"] != false {
			t.Fatalf("guild announcements %s", body)
		}
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/announcements", map[string]any{
			"channelId": g.AnnounceChannelID, "title": "Later", "body": "Not yet.",
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/announcements/enabled", map[string]any{
			"enabled": true,
		}, g.Cookie)
		must(t, status, body, http.StatusOK)

		when := time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/announcements", map[string]any{
			"channelId": g.AnnounceChannelID, "title": "Later", "body": "Not yet.",
			"scheduledAt": when,
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		announcementID := int(asMap(t, body)["id"].(float64))
		if asMap(t, body)["status"] != "scheduled" {
			t.Fatalf("scheduled %s", body)
		}
		status, _ = call(t, http.MethodDelete, "/api/guilds/"+g.ID+"/announcements/"+strconv.Itoa(announcementID), nil, g.Cookie)
		if status != http.StatusNoContent {
			t.Fatalf("delete announcement %d", status)
		}
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/announcements", map[string]any{
			"channelId": g.AnnounceChannelID, "title": "Canopy night", "body": "The canopy is open.",
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		if asMap(t, body)["status"] != "sent" || asMap(t, body)["messageId"] == "" {
			t.Fatalf("sent announcement %s", body)
		}
	})

	t.Run("announcement templates", func(t *testing.T) {
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/announcement-templates", map[string]any{
			"name": "Outage", "title": "{{ server }} downtime", "body": "{{ server }} pauses at {{ when }}. Posted by {{ author }}.",
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		templateID := int(asMap(t, body)["id"].(float64))
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/announcement-templates/"+strconv.Itoa(templateID)+"/render", map[string]any{
			"vars": map[string]string{"when": "Tonight"},
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		rendered := asMap(t, body)
		if rendered["title"] != "Canopy downtime" || !strings.Contains(rendered["body"].(string), "Tonight") || !strings.Contains(rendered["body"].(string), harness.UserName) {
			t.Fatalf("render %s", body)
		}
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/announcement-templates/"+strconv.Itoa(templateID), map[string]any{
			"name": "Outage", "title": "Updated", "body": "Plain text.",
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		status, _ = call(t, http.MethodDelete, "/api/guilds/"+g.ID+"/announcement-templates/"+strconv.Itoa(templateID), nil, g.Cookie)
		if status != http.StatusNoContent {
			t.Fatalf("delete template %d", status)
		}
	})

	t.Run("escalations and cases", func(t *testing.T) {
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/escalation-roles", map[string]any{
			"roles": []any{map[string]any{
				"roleId": g.ModRoleID, "tier": "mod", "maxDurationSeconds": 86400,
			}},
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/escalations", map[string]any{
			"userId": harness.TargetUserID, "roleId": g.ModRoleID, "duration": "4h", "reason": "Covering the night shift",
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		grant := asMap(t, body)
		if grant["status"] != "active" || grant["userName"] != harness.TargetName {
			t.Fatalf("grant %s", body)
		}
		grantID := int(grant["id"].(float64))
		status, body = call(t, http.MethodGet, "/api/guilds/"+g.ID+"/escalations", nil, g.Cookie)
		must(t, status, body, http.StatusOK)
		if !strings.Contains(string(body), "Covering the night shift") {
			t.Fatalf("escalations %s", body)
		}
		status, _ = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/escalations/"+strconv.Itoa(grantID)+"/revoke", map[string]any{
			"reason": "Shift ended",
		}, g.Cookie)
		if status != http.StatusNoContent {
			t.Fatalf("revoke %d", status)
		}
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/escalation-roles", map[string]any{
			"enabled": false,
			"roles": []any{map[string]any{
				"roleId": g.ModRoleID, "tier": "mod", "maxDurationSeconds": 86400,
			}},
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		if asMap(t, body)["enabled"] != false {
			t.Fatalf("firecall %s", body)
		}
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/escalations", map[string]any{
			"userId": harness.TargetUserID, "roleId": g.ModRoleID, "duration": "4h", "reason": "Covering the night shift",
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/escalation-roles", map[string]any{
			"enabled": true,
			"roles": []any{map[string]any{
				"roleId": g.ModRoleID, "tier": "mod", "maxDurationSeconds": 86400,
			}},
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		status, body = call(t, http.MethodGet, "/api/guilds/"+g.ID+"/cases", nil, g.Cookie)
		must(t, status, body, http.StatusOK)
		if !strings.Contains(string(body), "escalate") || !strings.Contains(string(body), harness.TargetName) {
			t.Fatalf("cases %s", body)
		}
	})

	t.Run("gate", func(t *testing.T) {
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/gate", map[string]any{
			"enabled": true, "deadlineSeconds": 86400, "warnBeforeSeconds": 3600, "minAge": 12,
			"kickReason":    "Did not finish the server application in time",
			"dmMessage":     "Welcome to {server}. You have {duration}.",
			"questions":     []string{"Where did you find us?"},
			"exemptRoleIds": []string{g.ModRoleID},
			"logChannelId":  g.GeneralChannelID,
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/gate", map[string]any{
			"enabled": true, "deadlineSeconds": 86400, "warnBeforeSeconds": 3600, "minAge": 21,
			"kickReason":      "Did not finish the server application in time",
			"dmMessage":       "Welcome to {server}. You have {duration}.",
			"questions":       []string{"Where did you find us?"},
			"exemptRoleIds":   []string{g.ModRoleID},
			"assignRoleIds":   []string{g.MemberRoleID},
			"unassignRoleIds": []string{g.MemberRoleID},
			"logChannelId":    g.GeneralChannelID,
			"reviewChannelId": g.AnnounceChannelID,
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/gate", map[string]any{
			"enabled": true, "deadlineSeconds": 86400, "warnBeforeSeconds": 3600, "minAge": 21,
			"kickReason":      "Did not finish the server application in time",
			"dmMessage":       "Welcome to {server}. You have {duration}.",
			"questions":       []string{"Where did you find us?"},
			"exemptRoleIds":   []string{g.ModRoleID},
			"assignRoleIds":   []string{g.MemberRoleID},
			"unassignRoleIds": []string{g.AdminRoleID},
			"logChannelId":    g.GeneralChannelID,
			"reviewChannelId": g.AnnounceChannelID,
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		if asMap(t, body)["enabled"] != true || asMap(t, body)["active"] != true || asMap(t, body)["minAge"] != float64(21) || asMap(t, body)["reviewChannelId"] != g.AnnounceChannelID || !strings.Contains(string(body), g.MemberRoleID) || !strings.Contains(string(body), g.AdminRoleID) {
			t.Fatalf("gate %s", body)
		}
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/gate", map[string]any{
			"active": false, "enabled": true, "deadlineSeconds": 86400, "warnBeforeSeconds": 3600, "minAge": 21,
			"kickReason":    "Did not finish the server application in time",
			"dmMessage":     "Welcome to {server}. You have {duration}.",
			"questions":     []string{"Where did you find us?"},
			"exemptRoleIds": []string{g.ModRoleID},
			"logChannelId":  g.GeneralChannelID,
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/gate/panel", map[string]any{
			"channelId": g.GeneralChannelID,
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/gate", map[string]any{
			"active": true, "enabled": true, "deadlineSeconds": 86400, "warnBeforeSeconds": 3600, "minAge": 21,
			"kickReason":    "Did not finish the server application in time",
			"dmMessage":     "Welcome to {server}. You have {duration}.",
			"questions":     []string{"Where did you find us?"},
			"exemptRoleIds": []string{g.ModRoleID},
			"logChannelId":  g.GeneralChannelID,
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		status, body = call(t, http.MethodGet, "/api/guilds/"+g.ID+"/gate/members", nil, g.Cookie)
		must(t, status, body, http.StatusOK)
		status, _ = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/gate/panel", map[string]any{
			"channelId": g.GeneralChannelID,
		}, g.Cookie)
		if status != http.StatusNoContent {
			t.Fatalf("gate panel %d", status)
		}
	})

	t.Run("reaction roles", func(t *testing.T) {
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/channels", map[string]any{
			"name": "Mod Logs", "purpose": "logging",
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		if asMap(t, body)["name"] != "mod-logs" {
			t.Fatalf("channel %s", body)
		}
		status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/roles", map[string]any{
			"name": "Helpers",
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		helperID, _ := asMap(t, body)["id"].(string)
		if asMap(t, body)["name"] != "Helpers" || helperID == "" {
			t.Fatalf("role %s", body)
		}

		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/reaction-roles/enabled", map[string]any{
			"enabled": false,
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		if asMap(t, body)["enabled"] != false {
			t.Fatalf("reactions off %s", body)
		}
		status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/reaction-roles/enabled", map[string]any{
			"enabled": true,
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		reactionPath := "/api/guilds/" + g.ID + "/reaction-roles"
		messageText := func(channelID, messageID string) (string, bool) {
			for _, message := range stack.Discord.Messages(channelID) {
				if message.ID == messageID {
					return message.Content, true
				}
			}
			return "", false
		}
		status, body = call(t, http.MethodPost, reactionPath+"/sets", map[string]any{
			"channelId": g.AnnounceChannelID, "body": "Pick your **DM** preference.",
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		dmSet := asMap(t, body)
		dmSetID := strconv.Itoa(int(dmSet["id"].(float64)))
		dmMessageID, _ := dmSet["messageId"].(string)
		if text, ok := messageText(g.AnnounceChannelID, dmMessageID); !ok || text != "Pick your **DM** preference." {
			t.Fatalf("set message %q %v", text, ok)
		}
		status, body = call(t, http.MethodPost, reactionPath+"/sets", map[string]any{
			"channelId": g.AnnounceChannelID, "body": "Pick your spaces.",
			"allowRoleIds": []string{g.MemberRoleID, g.MemberRoleID}, "blockRoleIds": []string{g.ModRoleID},
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		spaceSet := asMap(t, body)
		spaceSetID := strconv.Itoa(int(spaceSet["id"].(float64)))
		spaceMessageID, _ := spaceSet["messageId"].(string)
		if allow := spaceSet["allowRoleIds"].([]any); len(allow) != 1 || allow[0] != g.MemberRoleID {
			t.Fatalf("allow list %s", body)
		}
		status, body = call(t, http.MethodPost, reactionPath+"/sets", map[string]any{
			"channelId": g.AnnounceChannelID, "allowRoleIds": []string{"not-a-role"},
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)

		status, body = call(t, http.MethodPost, reactionPath+"/sets/"+dmSetID+"/roles", map[string]any{
			"emoji": "🔥", "roleId": g.MemberRoleID,
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		reactionID := strconv.Itoa(int(asMap(t, body)["id"].(float64)))
		status, body = call(t, http.MethodPost, reactionPath+"/sets/"+spaceSetID+"/roles", map[string]any{
			"emoji": "🔥", "roleId": helperID,
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		if text, _ := messageText(g.AnnounceChannelID, dmMessageID); !strings.HasPrefix(text, "Pick your **DM** preference.\n\n🔥 ") {
			t.Fatalf("set lines %q", text)
		}
		status, body = call(t, http.MethodPost, reactionPath+"/sets/"+spaceSetID+"/roles", map[string]any{
			"emoji": "oldname:" + g.EmojiID, "roleId": helperID,
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		if asMap(t, body)["emoji"] != "acorn:"+g.EmojiID {
			t.Fatalf("server emoji should use the current name %s", body)
		}
		if text, _ := messageText(g.AnnounceChannelID, spaceMessageID); !strings.Contains(text, "<:acorn:"+g.EmojiID+">") {
			t.Fatalf("custom emoji line %q", text)
		}
		status, body = call(t, http.MethodPost, reactionPath+"/sets/"+spaceSetID+"/roles", map[string]any{
			"emoji": "nope:999999999999999999", "roleId": helperID,
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		stack.Discord.AddEmoji(g.ID, "131313131313131313", "spark", true)
		status, body = call(t, http.MethodPost, reactionPath+"/sets/"+spaceSetID+"/roles", map[string]any{
			"emoji": "spark:131313131313131313", "roleId": helperID,
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)
		if text, _ := messageText(g.AnnounceChannelID, spaceMessageID); !strings.Contains(text, "<a:spark:131313131313131313>") {
			t.Fatalf("animated emoji line %q", text)
		}

		status, body = call(t, http.MethodGet, reactionPath, nil, g.Cookie)
		must(t, status, body, http.StatusOK)
		var listed struct {
			Sets []struct {
				ID    int `json:"id"`
				Roles []struct {
					Emoji  string `json:"emoji"`
					RoleID string `json:"roleId"`
				} `json:"roles"`
			} `json:"sets"`
		}
		if err := json.Unmarshal(body, &listed); err != nil || len(listed.Sets) != 2 {
			t.Fatalf("sets %s", body)
		}
		if listed.Sets[0].Roles[0].RoleID != g.MemberRoleID || listed.Sets[1].Roles[0].RoleID != helperID {
			t.Fatalf("each set keeps its own 🔥 role %s", body)
		}

		status, body = call(t, http.MethodPut, reactionPath+"/sets/"+dmSetID, map[string]any{
			"channelId": g.AnnounceChannelID, "body": "DM preferences", "embed": true,
			"embedTitle": "Communication", "embedColor": 0x5865F2,
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		if asMap(t, body)["messageId"] != dmMessageID {
			t.Fatalf("same channel should edit in place %s", body)
		}
		if text, _ := messageText(g.AnnounceChannelID, dmMessageID); !strings.HasPrefix(text, "Communication\nDM preferences") {
			t.Fatalf("embed edit %q", text)
		}
		status, body = call(t, http.MethodPut, reactionPath+"/sets/"+dmSetID, map[string]any{
			"channelId": g.GeneralChannelID, "body": "DM preferences",
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		movedID, _ := asMap(t, body)["messageId"].(string)
		if movedID == "" || movedID == dmMessageID {
			t.Fatalf("move should post a new message %s", body)
		}
		if _, ok := messageText(g.AnnounceChannelID, dmMessageID); ok {
			t.Fatal("old set message should be deleted after a move")
		}
		if text, _ := messageText(g.GeneralChannelID, movedID); !strings.Contains(text, "🔥") {
			t.Fatalf("moved message %q", text)
		}

		for i := 0; i < 19; i++ {
			status, body = call(t, http.MethodPost, reactionPath+"/sets/"+dmSetID+"/roles", map[string]any{
				"emoji": string(rune(0x1F600 + i)), "roleId": g.MemberRoleID,
			}, g.Cookie)
			must(t, status, body, http.StatusCreated)
		}
		status, body = call(t, http.MethodPost, reactionPath+"/sets/"+dmSetID+"/roles", map[string]any{
			"emoji": "🌰", "roleId": g.MemberRoleID,
		}, g.Cookie)
		must(t, status, body, http.StatusBadRequest)
		status, body = call(t, http.MethodPost, reactionPath+"/sets/"+spaceSetID+"/roles", map[string]any{
			"emoji": "🌰", "roleId": g.MemberRoleID,
		}, g.Cookie)
		must(t, status, body, http.StatusCreated)

		status, _ = call(t, http.MethodDelete, reactionPath+"/sets/"+spaceSetID+"/roles/"+reactionID, nil, g.Cookie)
		if status != http.StatusNotFound {
			t.Fatalf("a role from another set should not delete %d", status)
		}
		status, _ = call(t, http.MethodDelete, reactionPath+"/sets/"+dmSetID+"/roles/"+reactionID, nil, g.Cookie)
		if status != http.StatusNoContent {
			t.Fatalf("delete reaction %d", status)
		}
		status, _ = call(t, http.MethodDelete, reactionPath+"/sets/"+dmSetID, nil, g.Cookie)
		if status != http.StatusNoContent {
			t.Fatalf("delete set %d", status)
		}
		if _, ok := messageText(g.GeneralChannelID, movedID); ok {
			t.Fatal("deleting a set should delete its message")
		}
		status, body = call(t, http.MethodGet, reactionPath, nil, g.Cookie)
		must(t, status, body, http.StatusOK)
		if err := json.Unmarshal(body, &listed); err != nil || len(listed.Sets) != 1 {
			t.Fatalf("sets after delete %s", body)
		}
	})

	t.Run("member search", func(t *testing.T) {
		status, body = call(t, http.MethodGet, "/api/guilds/"+g.ID+"/members?q=fern", nil, g.Cookie)
		must(t, status, body, http.StatusOK)
		if !strings.Contains(string(body), harness.TargetUserID) || strings.Contains(string(body), harness.UserID) {
			t.Fatalf("members %s", body)
		}
	})
}

func TestTimedPurgeAPI(t *testing.T) {
	g := newGuild(t)
	guild := "/api/guilds/" + g.ID
	channelID := "777777777777777793"
	otherID := "777777777777777794"
	voiceID := "777777777777777795"
	stack.Discord.AddChannel(g.ID, channelID, "timed", 0)
	stack.Discord.AddChannel(g.ID, otherID, "memes", 0)
	stack.Discord.AddChannel(g.ID, voiceID, "talk", 2)
	stack.Discord.AddMessage(channelID, harness.TargetUserID, "keep me")

	status, body := call(t, http.MethodPut, guild+"/purges/enabled", map[string]any{"enabled": false}, g.GuestCookie)
	if status != http.StatusForbidden {
		t.Fatalf("guest toggle %d %s", status, body)
	}
	status, body = call(t, http.MethodPost, guild+"/purges", map[string]any{"channelId": channelID, "preset": "1h"}, g.GuestCookie)
	if status != http.StatusForbidden {
		t.Fatalf("guest save %d %s", status, body)
	}

	status, body = call(t, http.MethodPut, guild+"/purges/enabled", map[string]any{"enabled": false}, g.Cookie)
	must(t, status, body, http.StatusOK)
	if asMap(t, body)["enabled"] != false {
		t.Fatalf("enabled %s", body)
	}
	status, body = call(t, http.MethodPost, guild+"/purges", map[string]any{"channelId": channelID, "preset": "1h"}, g.Cookie)
	must(t, status, body, http.StatusOK)
	saved := asMap(t, body)
	if saved["preset"] != "1h" || saved["intervalSeconds"] != float64(3600) || saved["state"] != "paused" || saved["nextRunAt"] != nil {
		t.Fatalf("paused schedule %s", body)
	}
	if len(stack.Discord.Messages(channelID)) != 1 {
		t.Fatal("saving a schedule deleted a message")
	}

	status, body = call(t, http.MethodPost, guild+"/purges", map[string]any{"channelId": channelID, "cron": "* * * * * *"}, g.Cookie)
	if status != http.StatusBadRequest {
		t.Fatalf("six fields %d %s", status, body)
	}
	status, body = call(t, http.MethodPost, guild+"/purges", map[string]any{"channelId": channelID, "cron": "0 0 1 1 *"}, g.Cookie)
	if status != http.StatusBadRequest {
		t.Fatalf("once a year %d %s", status, body)
	}
	status, body = call(t, http.MethodGet, guild+"/purges", nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	if asMap(t, body)["schedules"].([]any)[0].(map[string]any)["preset"] != "1h" {
		t.Fatalf("rejected cron values changed the schedule %s", body)
	}

	status, body = call(t, http.MethodPost, guild+"/purges", map[string]any{"channelId": otherID, "cron": "* * * * *"}, g.Cookie)
	must(t, status, body, http.StatusOK)
	if asMap(t, body)["preset"] != "" || asMap(t, body)["cron"] != "* * * * *" || asMap(t, body)["intervalSeconds"] != float64(60) {
		t.Fatalf("every minute %s", body)
	}
	status, body = call(t, http.MethodPost, guild+"/purges", map[string]any{"channelId": otherID, "cron": "0 * * * *"}, g.Cookie)
	must(t, status, body, http.StatusOK)
	if asMap(t, body)["preset"] != "" || asMap(t, body)["cron"] != "0 * * * *" || asMap(t, body)["intervalSeconds"] != float64(3600) {
		t.Fatalf("hourly cron %s", body)
	}

	status, body = call(t, http.MethodGet, guild+"/purges/preview?cron="+url.QueryEscape("*/15 * * * *"), nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	var upcoming []time.Time
	for _, raw := range asMap(t, body)["upcoming"].([]any) {
		at, err := time.Parse(time.RFC3339, raw.(string))
		if err != nil {
			t.Fatalf("preview time %v %s", err, body)
		}
		upcoming = append(upcoming, at)
	}
	if len(upcoming) != 3 || upcoming[0].Minute()%15 != 0 || upcoming[0].After(time.Now().Add(15*time.Minute)) ||
		upcoming[1].Sub(upcoming[0]) != 15*time.Minute || upcoming[2].Sub(upcoming[1]) != 15*time.Minute {
		t.Fatalf("preview %s", body)
	}
	status, body = call(t, http.MethodGet, guild+"/purges/preview?cron="+url.QueryEscape("0 0 1 1 *"), nil, g.Cookie)
	if status != http.StatusBadRequest {
		t.Fatalf("preview once a year %d %s", status, body)
	}
	status, body = call(t, http.MethodGet, guild+"/purges", nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	listed := asMap(t, body)["schedules"].([]any)
	if len(listed) != 2 || listed[0].(map[string]any)["preset"] != "1h" {
		t.Fatalf("schedules %s", body)
	}

	status, body = call(t, http.MethodPost, guild+"/purges", map[string]any{"channelId": voiceID, "preset": "1h"}, g.Cookie)
	if status != http.StatusBadRequest || !strings.Contains(string(body), "Choose a text channel.") {
		t.Fatalf("voice %d %s", status, body)
	}

	status, body = call(t, http.MethodDelete, guild+"/purges/"+otherID, nil, g.GuestCookie)
	if status != http.StatusForbidden {
		t.Fatalf("guest delete %d %s", status, body)
	}
	status, body = call(t, http.MethodDelete, guild+"/purges/"+otherID, nil, g.Cookie)
	if status != http.StatusNoContent {
		t.Fatalf("delete %d %s", status, body)
	}
	status, body = call(t, http.MethodGet, guild+"/purges", nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	if len(asMap(t, body)["schedules"].([]any)) != 1 {
		t.Fatalf("after delete %s", body)
	}

	status, body = call(t, http.MethodPut, guild+"/purges/enabled", map[string]any{"enabled": true}, g.Cookie)
	must(t, status, body, http.StatusOK)
	status, body = call(t, http.MethodGet, guild+"/purges", nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	row := asMap(t, body)["schedules"].([]any)[0].(map[string]any)
	if row["state"] != "scheduled" || row["nextRunAt"] == nil {
		t.Fatalf("enabled schedule %s", body)
	}
	next, err := time.Parse(time.RFC3339Nano, row["nextRunAt"].(string))
	if err != nil {
		next, err = time.Parse(time.RFC3339, row["nextRunAt"].(string))
	}
	if err != nil || next.Before(time.Now().Add(50*time.Minute)) || next.After(time.Now().Add(70*time.Minute)) {
		t.Fatalf("next run %v %s", err, body)
	}
	if len(stack.Discord.Messages(channelID)) != 1 {
		t.Fatal("turning timed purge on deleted a message")
	}
}

func TestMessageLifetimeAPI(t *testing.T) {
	g := newGuild(t)
	guild := "/api/guilds/" + g.ID
	channelID := "777777777777777808"
	voiceID := "777777777777777809"
	stack.Discord.AddChannel(g.ID, channelID, "brief", 0)
	stack.Discord.AddChannel(g.ID, voiceID, "huddle", 2)

	status, body := call(t, http.MethodPost, guild+"/purges/lifetimes", map[string]any{"channelId": channelID, "preset": "1h"}, g.GuestCookie)
	if status != http.StatusForbidden {
		t.Fatalf("guest save %d %s", status, body)
	}
	status, body = call(t, http.MethodPost, guild+"/purges/lifetimes", map[string]any{"channelId": channelID, "preset": "12h"}, g.Cookie)
	if status != http.StatusBadRequest || !strings.Contains(string(body), "Choose how long messages last.") {
		t.Fatalf("unknown preset %d %s", status, body)
	}
	status, body = call(t, http.MethodPost, guild+"/purges/lifetimes", map[string]any{"channelId": voiceID, "preset": "1h"}, g.Cookie)
	if status != http.StatusBadRequest || !strings.Contains(string(body), "Choose a text channel.") {
		t.Fatalf("voice %d %s", status, body)
	}

	status, body = call(t, http.MethodPost, guild+"/purges/lifetimes", map[string]any{"channelId": channelID, "preset": "15m"}, g.Cookie)
	must(t, status, body, http.StatusOK)
	status, body = call(t, http.MethodPost, guild+"/purges/lifetimes", map[string]any{"channelId": channelID, "preset": "24h"}, g.Cookie)
	must(t, status, body, http.StatusOK)
	saved := asMap(t, body)
	if saved["preset"] != "24h" || saved["lifetimeSeconds"] != float64(86400) || saved["removed"] != float64(0) {
		t.Fatalf("saved lifetime %s", body)
	}
	status, body = call(t, http.MethodGet, guild+"/purges", nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	count := 0
	for _, item := range asMap(t, body)["lifetimes"].([]any) {
		if item.(map[string]any)["channelId"] == channelID {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("saving twice should replace the lifetime %s", body)
	}

	status, body = call(t, http.MethodDelete, guild+"/purges/lifetimes/"+channelID, nil, g.GuestCookie)
	if status != http.StatusForbidden {
		t.Fatalf("guest delete %d %s", status, body)
	}
	status, body = call(t, http.MethodDelete, guild+"/purges/lifetimes/"+channelID, nil, g.Cookie)
	if status != http.StatusNoContent {
		t.Fatalf("delete %d %s", status, body)
	}
	status, body = call(t, http.MethodDelete, guild+"/purges/lifetimes/"+channelID, nil, g.Cookie)
	if status != http.StatusNotFound {
		t.Fatalf("delete twice %d %s", status, body)
	}
}

func TestSelfDestructAPI(t *testing.T) {
	g := newGuild(t)
	guild := "/api/guilds/" + g.ID
	channelID := "777777777777777812"
	voiceID := "777777777777777813"
	stack.Discord.AddChannel(g.ID, channelID, "vanishing", 0)
	stack.Discord.AddChannel(g.ID, voiceID, "lounge", 2)

	status, body := call(t, http.MethodPost, guild+"/purges/self-destruct", map[string]any{"channelId": channelID, "preset": "1h"}, g.GuestCookie)
	if status != http.StatusForbidden {
		t.Fatalf("guest save %d %s", status, body)
	}
	status, body = call(t, http.MethodPost, guild+"/purges/self-destruct", map[string]any{"channelId": channelID, "preset": "12h"}, g.Cookie)
	if status != http.StatusBadRequest {
		t.Fatalf("unknown preset %d %s", status, body)
	}
	status, body = call(t, http.MethodPost, guild+"/purges/self-destruct", map[string]any{"channelId": voiceID, "preset": "1h"}, g.Cookie)
	if status != http.StatusBadRequest || !strings.Contains(string(body), "Choose a text channel.") {
		t.Fatalf("voice %d %s", status, body)
	}
	status, body = call(t, http.MethodPost, guild+"/purges/self-destruct", map[string]any{"channelId": channelID, "preset": "4h"}, g.Cookie)
	must(t, status, body, http.StatusOK)
	if saved := asMap(t, body); saved["preset"] != "4h" || saved["lifetimeSeconds"] != float64(14400) || saved["waiting"] != float64(0) {
		t.Fatalf("saved self-destruct %s", body)
	}

	status, body = call(t, http.MethodDelete, guild+"/purges/self-destruct/"+channelID, nil, g.GuestCookie)
	if status != http.StatusForbidden {
		t.Fatalf("guest delete %d %s", status, body)
	}
	status, body = call(t, http.MethodDelete, guild+"/purges/self-destruct/"+channelID, nil, g.Cookie)
	if status != http.StatusNoContent {
		t.Fatalf("delete %d %s", status, body)
	}
	status, body = call(t, http.MethodDelete, guild+"/purges/self-destruct/"+channelID, nil, g.Cookie)
	if status != http.StatusNotFound {
		t.Fatalf("delete twice %d %s", status, body)
	}
}

func putProfile(t *testing.T, g *harness.Guild, nick string) (int, []byte) {
	t.Helper()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	if err := form.WriteField("nick", nick); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := request(t, http.MethodPut, "/api/guilds/"+g.ID+"/profile", nil, g.Cookie)
	req.Body = io.NopCloser(&buf)
	req.ContentLength = int64(buf.Len())
	req.Header.Set("Content-Type", form.FormDataContentType())
	res := do(t, req)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, body
}

func postProfile(t *testing.T, g *harness.Guild, nick string) (int, []byte) {
	t.Helper()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	if err := form.WriteField("nick", nick); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := request(t, http.MethodPost, "/api/guilds/"+g.ID+"/profile", nil, g.Cookie)
	req.Body = io.NopCloser(&buf)
	req.ContentLength = int64(buf.Len())
	req.Header.Set("Content-Type", form.FormDataContentType())
	res := do(t, req)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, body
}

func TestTicketChannels(t *testing.T) {
	g := newGuild(t)
	billingCategory := makeCategory(t, g, "Billing lane")
	accountCategory := makeCategory(t, g, "Account lane")
	status, body := call(t, http.MethodPut, "/api/guilds/"+g.ID+"/tickets", map[string]any{
		"enabled": true, "panelChannelId": g.GeneralChannelID, "panelTitle": "Help", "panelBody": "Tell us what you need.",
		"channels": []any{
			ticketChannel(0, "Billing", "Bills and refunds", billingCategory, g.ModRoleID, ""),
			ticketChannel(0, "Account help", "Login and access", accountCategory, g.ModRoleID, g.AnnounceChannelID),
		},
	}, g.Cookie)
	must(t, status, body, http.StatusOK)
	channels := asMap(t, body)["channels"].([]any)
	if len(channels) != 2 || channels[0].(map[string]any)["name"] != "Billing" || channels[1].(map[string]any)["name"] != "Account help" {
		t.Fatalf("order %s", body)
	}
	if channels[0].(map[string]any)["logChannelId"] != "" {
		t.Fatalf("empty transcript destination %s", body)
	}
	billingID := int64(channels[0].(map[string]any)["id"].(float64))
	accountID := int64(channels[1].(map[string]any)["id"].(float64))

	status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/tickets", map[string]any{
		"enabled": true, "panelChannelId": g.GeneralChannelID, "panelTitle": "Help", "panelBody": "Tell us what you need.",
		"channels": []any{
			ticketChannel(accountID, "Account help", "Login and access", accountCategory, g.ModRoleID, g.AnnounceChannelID),
			ticketChannel(billingID, "Billing", "Bills and refunds", billingCategory, g.ModRoleID, ""),
		},
	}, g.Cookie)
	must(t, status, body, http.StatusOK)
	channels = asMap(t, body)["channels"].([]any)
	if channels[0].(map[string]any)["name"] != "Account help" || channels[1].(map[string]any)["name"] != "Billing" {
		t.Fatalf("reordered %s", body)
	}

	status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/tickets", map[string]any{
		"panelChannelId": g.GeneralChannelID,
		"channels":       []any{ticketChannel(0, "  ", "Billing", billingCategory, g.ModRoleID, "")},
	}, g.Cookie)
	must(t, status, body, http.StatusBadRequest)
	if !strings.Contains(string(body), "Name the ticket channel.") {
		t.Fatalf("blank name %s", body)
	}

	status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/tickets", map[string]any{
		"panelChannelId": g.GeneralChannelID,
		"channels": []any{
			ticketChannel(0, "Billing", "Bills", billingCategory, g.ModRoleID, ""),
			ticketChannel(0, "billing", "Other bills", accountCategory, g.ModRoleID, ""),
		},
	}, g.Cookie)
	must(t, status, body, http.StatusBadRequest)
	if !strings.Contains(string(body), "Ticket channel names have to be different.") {
		t.Fatalf("duplicate %s", body)
	}

	lanes := make([]any, 0, 9)
	for i := 1; i <= 9; i++ {
		lanes = append(lanes, ticketChannel(0, fmt.Sprintf("Lane %d", i), "A purpose", billingCategory, g.ModRoleID, ""))
	}
	status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/tickets", map[string]any{
		"panelChannelId": g.GeneralChannelID, "channels": lanes,
	}, g.Cookie)
	must(t, status, body, http.StatusBadRequest)
	if !strings.Contains(string(body), "A server can have 8 ticket channels.") {
		t.Fatalf("ninth %s", body)
	}

	status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/tickets", map[string]any{
		"enabled": true, "panelChannelId": g.GeneralChannelID, "panelTitle": "Help", "panelBody": "Tell us what you need.",
		"channels": []any{ticketChannel(0, "Help", "Tell us what you need.", billingCategory, g.ModRoleID, g.AnnounceChannelID)},
	}, g.Cookie)
	must(t, status, body, http.StatusOK)
	status, body = call(t, http.MethodPost, "/api/guilds/"+g.ID+"/tickets/panel", nil, g.Cookie)
	if status != http.StatusNoContent {
		t.Fatalf("panel %d %s", status, body)
	}
}

func makeCategory(t *testing.T, g *harness.Guild, name string) string {
	t.Helper()
	status, body := call(t, http.MethodPost, "/api/guilds/"+g.ID+"/channels", map[string]any{
		"name": name, "purpose": "ticket-category",
	}, g.Cookie)
	must(t, status, body, http.StatusCreated)
	id, _ := asMap(t, body)["id"].(string)
	if id == "" {
		t.Fatalf("category %s", body)
	}
	return id
}

func ticketChannel(id int64, name, purpose, categoryID, roleID, logID string) map[string]any {
	return map[string]any{
		"id": id, "name": name, "purpose": purpose, "enabled": true,
		"categoryId": categoryID, "supportRoleId": roleID, "logChannelId": logID,
	}
}

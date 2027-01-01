//go:build e2e

package e2e_test

import (
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/BoxingOctopusCreative/SquirrelBot/e2e/harness"
	"github.com/bwmarrin/discordgo"
)

func TestSetupCheck(t *testing.T) {
	g := newGuild(t)
	session := agentSession(t, connectAgent(t, g, false, "write").Access)
	with := func(args map[string]any) map[string]any {
		if args == nil {
			args = map[string]any{}
		}
		args["serverId"] = g.ID
		return args
	}
	run := func(name string, args map[string]any) map[string]any {
		t.Helper()
		return toolOK(t, session, name, with(args))
	}
	check := func(feature string) map[string]any {
		t.Helper()
		// Discord would announce the changes this test makes to the mock.
		stack.Bot.ForgetSetup(g.ID)
		return run("check_setup", map[string]any{"feature": feature})
	}
	ready := func(feature string) map[string]any {
		t.Helper()
		got := check(feature)
		if got["ready"] != true {
			t.Fatalf("%s should be ready: %v", feature, got)
		}
		return got
	}
	broken := func(feature, list, want string) {
		t.Helper()
		got := check(feature)
		if list == "problems" && got["ready"] != false {
			t.Errorf("%s should not be ready: %v", feature, got)
		}
		for _, text := range got[list].([]any) {
			if strings.Contains(text.(string), want) {
				return
			}
		}
		t.Errorf("%s has no %s with %q: %v", feature, list, want, got[list])
	}
	first := func(got map[string]any, key string) map[string]any {
		t.Helper()
		items, _ := got[key].([]any)
		if len(items) == 0 {
			t.Fatalf("no %s in %v", key, got)
		}
		return items[0].(map[string]any)
	}

	run("set_feature_enabled", map[string]any{"feature": "announcements", "enabled": true})
	sent := run("post_announcement", map[string]any{"channelId": g.AnnounceChannelID, "title": "Hello", "body": "It works"})
	post := first(ready("announcements"), "posts")
	embed := first(post, "embeds")
	if post["status"] != "posted" || post["id"] != sent["id"] || embed["title"] != "Hello" || embed["description"] != "It works" ||
		post["url"] != "https://discord.com/channels/"+g.ID+"/"+g.AnnounceChannelID+"/"+sent["messageId"].(string) {
		t.Fatalf("announcement %v", post)
	}
	stack.Discord.RemoveMessage(sent["messageId"].(string))
	// A deleted announcement is worth knowing, but the feature still works.
	if post := first(ready("announcements"), "posts"); post["status"] != "missing" {
		t.Fatalf("deleted announcement %v", post)
	}
	stack.Discord.SetOverwrite(g.AnnounceChannelID, g.BotRoleID, 0, discordgo.PermissionSendMessages)
	broken("announcements", "problems", "Send Messages")
	stack.Discord.SetOverwrite(g.AnnounceChannelID, g.BotRoleID, 0, 0)

	run("set_feature_enabled", map[string]any{"feature": "reaction_roles", "enabled": true})
	broken("reaction_roles", "problems", "no role set")
	set := run("save_reaction_role_set", map[string]any{"channelId": g.GeneralChannelID, "body": "Pick a role"})
	setID := first(run("get_settings", map[string]any{"feature": "reaction_roles"}), "sets")["id"]
	broken("reaction_roles", "problems", "has no roles")
	run("add_reaction_role", map[string]any{"setId": setID, "emoji": "🐿️", "roleId": g.MemberRoleID})
	post = first(ready("reaction_roles"), "posts")
	messageID := post["url"].(string)[strings.LastIndex(post["url"].(string), "/")+1:]
	stack.Discord.React(messageID, "🐿️", 3)
	reaction := first(first(ready("reaction_roles"), "posts"), "reactions")
	if reaction["emoji"] != "🐿️" || reaction["members"] != float64(3) {
		t.Fatalf("reaction %v, set %v", reaction, set)
	}
	stack.Discord.AddRole(g.ID, g.MemberRoleID, "Members", 90, false)
	broken("reaction_roles", "problems", "Move SquirrelBot's role above Members")
	stack.Discord.AddRole(g.ID, g.MemberRoleID, "Members", 10, false)
	stack.Discord.RemoveMessage(messageID)
	broken("reaction_roles", "problems", "deleted from Discord")

	run("update_channel_locks", map[string]any{"enabled": true})
	broken("channel_locks", "warnings", "only administrators can talk")
	broken("channel_locks", "warnings", "/archive does not work yet")
	archive := run("create_channel", map[string]any{"name": "Archive", "purpose": "archive-category"})["id"]
	run("update_channel_locks", map[string]any{"allowedRoleIds": []string{g.ModRoleID}, "archiveCategoryId": archive})
	if warnings := ready("channel_locks")["warnings"].([]any); len(warnings) != 0 {
		t.Fatalf("channel locks warnings %v", warnings)
	}
	stack.Discord.SetRolePermissions(g.ID, g.BotRoleID, discordgo.PermissionViewChannel|discordgo.PermissionManageChannels|discordgo.PermissionManageRoles)
	broken("channel_locks", "problems", "Create Private Threads")
	stack.Discord.SetRolePermissions(g.ID, g.BotRoleID, harness.InvitePermissions)

	run("update_mutes", map[string]any{"enabled": true})
	broken("mutes", "warnings", "only works with a channel")
	stack.Discord.AddRole(g.ID, "555555555555555593", "Muted", 5, false)
	run("update_mutes", map[string]any{"roleId": "555555555555555593"})
	waitUntil(t, func() bool { return len(ready("mutes")["warnings"].([]any)) == 0 })
	stack.Discord.SetOverwrite(g.GeneralChannelID, "555555555555555593", 0, 0)
	broken("mutes", "warnings", "Talking is not turned off for the Muted role in general")
	stack.Discord.AddRole(g.ID, "555555555555555593", "Muted", 90, false)
	broken("mutes", "problems", "Move SquirrelBot's role above Muted")

	run("update_release_notes", map[string]any{"enabled": true})
	broken("release_notes", "problems", "No channel is chosen for release notes")
	run("update_release_notes", map[string]any{"channelId": g.AnnounceChannelID, "roleId": g.MemberRoleID})
	ready("release_notes")
	stack.Discord.SetOverwrite(g.AnnounceChannelID, g.BotRoleID, 0, discordgo.PermissionMentionEveryone)
	broken("release_notes", "problems", "Mention Everyone")
	stack.Discord.SetOverwrite(g.AnnounceChannelID, g.BotRoleID, 0, 0)

	category := run("create_channel", map[string]any{"name": "Tickets", "purpose": "ticket-category"})["id"]
	run("update_tickets", map[string]any{"enabled": true, "panelChannelId": g.GeneralChannelID, "panelTitle": "Help", "panelBody": "Open one", "channels": []map[string]any{
		{"name": "Support", "purpose": "Questions", "enabled": true, "categoryId": category, "supportRoleId": g.ModRoleID, "logChannelId": g.AnnounceChannelID},
	}})
	broken("tickets", "problems", "has not been posted")
	run("post_ticket_panel", nil)
	if post := first(ready("tickets"), "posts"); len(post["buttons"].([]any)) == 0 {
		t.Fatalf("ticket panel %v", post)
	}
	broken("tickets", "warnings", "Every member can see announcements")

	review := run("create_channel", map[string]any{"name": "review", "purpose": "confession-review"})["id"]
	run("set_feature_enabled", map[string]any{"feature": "confessions", "enabled": true})
	run("save_confession_room", map[string]any{"name": "Secrets", "reviewChannelId": review, "channelId": g.GeneralChannelID})
	confessions := ready("confessions")
	if len(confessions["warnings"].([]any)) != 0 {
		t.Fatalf("a hidden review channel should not warn: %v", confessions)
	}
	if post := first(confessions, "posts"); post["status"] != "posted" || post["text"] != nil || post["embeds"] != nil {
		t.Fatalf("a confession button must not come with text: %v", post)
	}

	broken("server_application", "problems", "No channel is chosen for application reviews")
	// Reviews go to the mod log when no other channel is chosen.
	run("update_general_settings", map[string]any{"modLogChannelId": g.AnnounceChannelID})
	for _, item := range check("server_application")["channels"].([]any) {
		if channel := item.(map[string]any); channel["use"] == "application reviews" && channel["id"] != g.AnnounceChannelID {
			t.Errorf("review channel %v", channel)
		}
	}
	for _, text := range check("server_application")["problems"].([]any) {
		if strings.Contains(text.(string), "application reviews") {
			t.Errorf("the mod log should do for reviews: %v", text)
		}
	}

	run("update_automod", map[string]any{"enabled": true, "action": "kick"})
	ready("automod")
	stack.Discord.SetRolePermissions(g.ID, g.BotRoleID, discordgo.PermissionViewChannel)
	broken("automod", "problems", "Kick Members")

	// The rest only have to answer. A new server has nothing set up for most of them.
	for _, feature := range []string{"general", "welcome", "logging", "starboard", "levels", "birthdays", "release_notes", "server_application", "introductions", "timed_purge", "thread_cleanup"} {
		if got := check(feature); got["feature"] != feature {
			t.Errorf("%s: %v", feature, got)
		}
	}
	toolRefused(t, session, "check_setup", with(map[string]any{"feature": "commands"}), "no check")

	status, body := call(t, http.MethodGet, "/api/guilds/"+g.ID+"/checks/general", nil, g.GuestCookie)
	must(t, status, body, http.StatusForbidden)
}

// A saved panel channel can be any id, so a check must not read another server's messages.
func TestSetupCheckStaysInItsServer(t *testing.T) {
	g, other := newGuild(t), newGuild(t)
	status, body := call(t, http.MethodPut, "/api/guilds/"+g.ID+"/starboard", map[string]any{
		"enabled": true, "channelId": other.GeneralChannelID, "emoji": "⭐", "threshold": 3,
	}, g.Cookie)
	must(t, status, body, http.StatusOK)
	status, body = call(t, http.MethodGet, "/api/guilds/"+g.ID+"/checks/starboard", nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	got := asMap(t, body)
	channel := got["channels"].([]any)[0].(map[string]any)
	if channel["found"] != false || channel["name"] != "" || !slices.Contains(got["problems"].([]any), any("The channel for the starboard is gone.")) {
		t.Fatalf("check %s", body)
	}
}

// Agents check every feature at once. Discord limits how often a server's channels and roles
// can be read, so those checks share one look.
func TestSetupChecksShareRequests(t *testing.T) {
	g := newGuild(t)
	features := []string{"announcements", "automod", "birthdays", "confessions", "general", "introductions", "levels", "logging",
		"reaction_roles", "server_application", "starboard", "thread_cleanup", "tickets", "timed_purge", "welcome"}
	roles := "GET guilds/" + g.ID + "/roles"
	before := stack.Discord.Requests(roles)
	var group sync.WaitGroup
	for _, feature := range features {
		group.Add(1)
		go func() {
			defer group.Done()
			if status, body := call(t, http.MethodGet, "/api/guilds/"+g.ID+"/checks/"+feature, nil, g.Cookie); status != http.StatusOK {
				t.Errorf("%s: %d %s", feature, status, body)
			}
		}()
	}
	group.Wait()
	if got := stack.Discord.Requests(roles) - before; got != 1 {
		t.Errorf("%d checks read the roles %d times, want 1", len(features), got)
	}
	// A channel made through the dashboard shows up in the next check.
	status, body := call(t, http.MethodPost, "/api/guilds/"+g.ID+"/channels", map[string]any{"name": "stars", "purpose": "starboard"}, g.Cookie)
	if status >= 300 {
		t.Fatalf("create channel: %d %s", status, body)
	}
	id := asMap(t, body)["id"]
	status, body = call(t, http.MethodPut, "/api/guilds/"+g.ID+"/starboard", map[string]any{"enabled": true, "channelId": id, "emoji": "⭐", "threshold": 3}, g.Cookie)
	must(t, status, body, http.StatusOK)
	status, body = call(t, http.MethodGet, "/api/guilds/"+g.ID+"/checks/starboard", nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	if asMap(t, body)["ready"] != true {
		t.Errorf("starboard %s", body)
	}
}

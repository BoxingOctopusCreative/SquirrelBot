//go:build e2e

package e2e_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/e2e/harness"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/discordmock"
	"github.com/bwmarrin/discordgo"
)

const day = 24 * time.Hour

func idleThread(name string, idle time.Duration) discordmock.Thread {
	return discordmock.Thread{Name: name, LastPost: time.Now().Add(-idle)}
}

func threadIs(t *testing.T, id, name string, exists, archived, locked bool) {
	t.Helper()
	gotExists, gotArchived, gotLocked := stack.Discord.ThreadStatus(id)
	if gotExists != exists || gotArchived != archived || gotLocked != locked {
		t.Errorf("%s: exists %v archived %v locked %v, want %v %v %v", name, gotExists, gotArchived, gotLocked, exists, archived, locked)
	}
}

func saveThreadRule(t *testing.T, g *harness.Guild, channelID, idle, action string) {
	t.Helper()
	status, body := call(t, http.MethodPost, "/api/guilds/"+g.ID+"/thread-cleanup",
		map[string]any{"channelId": channelID, "idle": idle, "action": action}, g.Cookie)
	must(t, status, body, http.StatusOK)
}

func threadRule(t *testing.T, g *harness.Guild, channelID string) map[string]any {
	t.Helper()
	status, body := call(t, http.MethodGet, "/api/guilds/"+g.ID+"/thread-cleanup", nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	return findRow(t, body, "rules", channelID)
}

func sweepThreads(t *testing.T, g *harness.Guild, channelID string) {
	t.Helper()
	if err := stack.MakeThreadCleanupDue(t.Context(), g.ID, channelID); err != nil {
		t.Fatal(err)
	}
	stack.Bot.RunDueThreadCleanups(t.Context())
}

func TestThreadCleanupArchives(t *testing.T) {
	g := newGuild(t)
	forumID := stack.Discord.AddChannel(g.ID, "", "help-forum", int(discordgo.ChannelTypeGuildForum))
	otherID := stack.Discord.AddChannel(g.ID, "", "other-forum", int(discordgo.ChannelTypeGuildForum))
	dead := stack.Discord.AddThread(g.ID, forumID, idleThread("dead", 8*day))
	busy := stack.Discord.AddThread(g.ID, forumID, idleThread("busy", 6*day))
	elsewhere := stack.Discord.AddThread(g.ID, otherID, idleThread("elsewhere", 30*day))
	pinned := idleThread("pinned", 30*day)
	pinned.Pinned = true
	pinnedID := stack.Discord.AddThread(g.ID, forumID, pinned)
	reopened := idleThread("reopened", 30*day)
	reopened.Changed = time.Now().Add(-time.Hour)
	reopenedID := stack.Discord.AddThread(g.ID, forumID, reopened)

	saveThreadRule(t, g, forumID, "7d", "archive")
	stack.Bot.RunDueThreadCleanups(t.Context())
	threadIs(t, dead, "dead", true, true, false)
	threadIs(t, busy, "busy", true, false, false)
	threadIs(t, elsewhere, "elsewhere", true, false, false)
	threadIs(t, pinnedID, "pinned", true, false, false)
	threadIs(t, reopenedID, "reopened", true, false, false)
	rule := threadRule(t, g, forumID)
	if rule["handled"] != float64(1) || rule["error"] != "" || rule["lastSweepAt"] == nil || rule["state"] != "active" {
		t.Fatalf("rule after a sweep %v", rule)
	}
}

func TestThreadCleanupCloses(t *testing.T) {
	g := newGuild(t)
	textID := stack.Discord.AddChannel(g.ID, "", "projects", int(discordgo.ChannelTypeGuildText))
	open := stack.Discord.AddThread(g.ID, textID, idleThread("open", 8*day))
	auto := idleThread("auto-archived", 8*day)
	auto.Archived = true
	autoID := stack.Discord.AddThread(g.ID, textID, auto)
	private := idleThread("private", 8*day)
	private.Archived, private.Private = true, true
	privateID := stack.Discord.AddThread(g.ID, textID, private)
	recent := idleThread("recent", day)
	recent.Archived = true
	recentID := stack.Discord.AddThread(g.ID, textID, recent)

	saveThreadRule(t, g, textID, "7d", "close")
	stack.Bot.RunDueThreadCleanups(t.Context())
	threadIs(t, open, "open", true, true, true)
	threadIs(t, autoID, "auto-archived", true, true, true)
	threadIs(t, privateID, "private", true, true, true)
	threadIs(t, recentID, "recent", true, true, false)

	sweepThreads(t, g, textID)
	if rule := threadRule(t, g, textID); rule["handled"] != float64(3) {
		t.Fatalf("closed threads were closed again %v", rule)
	}
}

func TestThreadCleanupDeletes(t *testing.T) {
	g := newGuild(t)
	logID := stack.Discord.AddChannel(g.ID, "", "mod-log", int(discordgo.ChannelTypeGuildText))
	status, body := call(t, http.MethodPatch, "/api/guilds/"+g.ID, map[string]any{"modLogChannelId": logID, "prefix": "!"}, g.Cookie)
	must(t, status, body, http.StatusOK)
	forumID := stack.Discord.AddChannel(g.ID, "", "clips", int(discordgo.ChannelTypeGuildMedia))
	open := stack.Discord.AddThread(g.ID, forumID, idleThread("open", 40*day))
	archived := idleThread("archived", 40*day)
	archived.Archived, archived.Locked = true, true
	archivedID := stack.Discord.AddThread(g.ID, forumID, archived)
	fresh := stack.Discord.AddThread(g.ID, forumID, idleThread("fresh", 20*day))

	saveThreadRule(t, g, forumID, "30d", "delete")
	stack.Bot.RunDueThreadCleanups(t.Context())
	threadIs(t, open, "open during the grace period", true, false, false)

	sweepThreads(t, g, forumID)
	threadIs(t, open, "open", false, false, false)
	threadIs(t, archivedID, "archived", false, false, false)
	threadIs(t, fresh, "fresh", true, false, false)
	logged := stack.Discord.Messages(logID)
	if len(logged) != 1 || !strings.Contains(logged[0].Content, "Deleted 2 threads") || !strings.Contains(logged[0].Content, "archived") {
		t.Fatalf("mod log %#v", logged)
	}
}

// A long backlog takes several sweeps, and none of it is skipped at a page or budget edge.
func TestThreadCleanupBacklog(t *testing.T) {
	g := newGuild(t)
	forumID := stack.Discord.AddChannel(g.ID, "", "archive-heavy", int(discordgo.ChannelTypeGuildForum))
	// 520 recent archived threads fill more pages than one sweep reads. The old ones are behind them.
	for i := range 520 {
		thread := idleThread(fmt.Sprintf("recent %d", i), time.Duration(i)*time.Second)
		thread.Archived = true
		stack.Discord.AddThread(g.ID, forumID, thread)
	}
	old := []string{}
	same := time.Now().Add(-20 * day)
	for i := range 40 {
		thread := discordmock.Thread{Name: fmt.Sprintf("old %d", i), LastPost: same, Archived: true}
		old = append(old, stack.Discord.AddThread(g.ID, forumID, thread))
	}
	saveThreadRule(t, g, forumID, "7d", "close")
	for range 4 {
		sweepThreads(t, g, forumID)
	}
	for i, id := range old {
		threadIs(t, id, fmt.Sprintf("old %d", i), true, true, true)
	}
	if rule := threadRule(t, g, forumID); rule["handled"] != float64(40) {
		t.Fatalf("handled %v, want 40", rule["handled"])
	}
}

func TestThreadCleanupStops(t *testing.T) {
	g := newGuild(t)
	guild := "/api/guilds/" + g.ID
	forumID := stack.Discord.AddChannel(g.ID, "", "forum", int(discordgo.ChannelTypeGuildForum))
	thread := stack.Discord.AddThread(g.ID, forumID, idleThread("quiet", 9*day))
	saveThreadRule(t, g, forumID, "7d", "archive")

	status, body := call(t, http.MethodPut, guild+"/thread-cleanup/enabled", map[string]any{"enabled": false}, g.Cookie)
	must(t, status, body, http.StatusOK)
	sweepThreads(t, g, forumID)
	threadIs(t, thread, "paused", true, false, false)
	if state := threadRule(t, g, forumID)["state"]; state != "paused" {
		t.Fatalf("state %v", state)
	}
	status, body = call(t, http.MethodPut, guild+"/thread-cleanup/enabled", map[string]any{"enabled": true}, g.Cookie)
	must(t, status, body, http.StatusOK)

	stack.Discord.ForbidChannel(forumID)
	sweepThreads(t, g, forumID)
	if rule := threadRule(t, g, forumID); !strings.Contains(fmt.Sprint(rule["error"]), "Manage Threads") || rule["state"] != "active" {
		t.Fatalf("refused sweep %v", rule)
	}
	stack.Discord.RemoveChannel(forumID)
	sweepThreads(t, g, forumID)
	if rule := threadRule(t, g, forumID); rule["state"] != "missing" {
		t.Fatalf("missing channel %v", rule)
	}
}

func TestThreadCleanupAPI(t *testing.T) {
	g := newGuild(t)
	path := "/api/guilds/" + g.ID + "/thread-cleanup"
	forumID := stack.Discord.AddChannel(g.ID, "", "forum", int(discordgo.ChannelTypeGuildForum))
	voiceID := stack.Discord.AddChannel(g.ID, "", "huddle", int(discordgo.ChannelTypeGuildVoice))
	foreignID := newGuild(t).GeneralChannelID
	good := map[string]any{"channelId": forumID, "idle": "2w", "action": "close"}

	for _, try := range []struct{ method, path string }{
		{http.MethodGet, path}, {http.MethodPost, path}, {http.MethodPut, path + "/enabled"}, {http.MethodDelete, path + "/" + forumID},
	} {
		if status, body := call(t, try.method, try.path, good, g.GuestCookie); status != http.StatusForbidden {
			t.Errorf("guest %s %d %s", try.method, status, body)
		}
	}
	for _, bad := range []struct{ channel, idle, action, want string }{
		{voiceID, "2w", "close", "Choose a text, announcement, forum, or media channel."},
		{foreignID, "2w", "close", "Choose a text, announcement, forum, or media channel."},
		{forumID, "5m", "close", "from 1 hour to 365 days"},
		{forumID, "", "close", "Write the idle time"},
		{forumID, "2w", "nuke", "Choose archive, close, or delete."},
	} {
		status, body := call(t, http.MethodPost, path, map[string]any{"channelId": bad.channel, "idle": bad.idle, "action": bad.action}, g.Cookie)
		if status != http.StatusBadRequest || !strings.Contains(string(body), bad.want) {
			t.Errorf("%+v: %d %s", bad, status, body)
		}
	}
	status, body := call(t, http.MethodPost, path, good, g.Cookie)
	must(t, status, body, http.StatusOK)
	saved := asMap(t, body)
	if saved["idleLabel"] != "14 days" || saved["action"] != "close" || saved["state"] != "active" {
		t.Fatalf("saved %s", body)
	}
	status, body = call(t, http.MethodGet, path, nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	if text := string(body); !strings.Contains(text, `"name":"forum"`) || strings.Contains(text, "huddle") {
		t.Fatalf("channels %s", body)
	}
	status, body = call(t, http.MethodDelete, path+"/"+forumID, nil, g.Cookie)
	must(t, status, body, http.StatusNoContent)
	status, body = call(t, http.MethodDelete, path+"/"+forumID, nil, g.Cookie)
	must(t, status, body, http.StatusNotFound)
}

func TestThreadCleanupCommand(t *testing.T) {
	g := newGuild(t)
	forumID := stack.Discord.AddChannel(g.ID, "", "forum", int(discordgo.ChannelTypeGuildForum))
	run := func(member *discordgo.Member, name string, options ...*discordgo.ApplicationCommandInteractionDataOption) string {
		t.Helper()
		sub := &discordgo.ApplicationCommandInteractionDataOption{
			Name: name, Type: discordgo.ApplicationCommandOptionSubCommand, Options: options,
		}
		interaction := moderatorCommand(t, g, "thread-cleanup", g.GeneralChannelID, sub)
		if member != nil {
			interaction = commandInteraction(t, g, "thread-cleanup", g.GeneralChannelID, member, sub)
		}
		stack.Bot.HandleInteraction(interaction)
		reply, _ := stack.Discord.InteractionContent(interaction.ID)
		return reply
	}
	channel := &discordgo.ApplicationCommandInteractionDataOption{
		Name: "channel", Type: discordgo.ApplicationCommandOptionChannel, Value: forumID,
	}
	expect := func(reply, want string) {
		t.Helper()
		if !strings.Contains(reply, want) {
			t.Fatalf("reply %q, want %q", reply, want)
		}
	}
	guest := &discordgo.Member{User: &discordgo.User{ID: harness.GuestUserID, Username: "guest"}, Roles: []string{g.MemberRoleID}}
	expect(run(guest, "set", channel, stringOption("idle", "7d"), stringOption("action", "delete")), "You don't have permission")
	expect(run(nil, "list"), "No channels have thread cleanup yet.")
	expect(run(nil, "set", channel, stringOption("idle", "whenever"), stringOption("action", "archive")), "Write the idle time")
	expect(run(nil, "set", channel, stringOption("idle", "36h"), stringOption("action", "archive")), "Archive threads in <#"+forumID+"> after 36 hours idle.")
	expect(run(nil, "set", channel, stringOption("idle", "30d"), stringOption("action", "delete")), "can't be recovered")
	expect(run(nil, "list"), "Delete threads in <#"+forumID+"> after 30 days idle.")
	if rule := threadRule(t, g, forumID); rule["action"] != "delete" {
		t.Fatalf("dashboard shows %v", rule)
	}
	expect(run(nil, "remove", channel), "Thread cleanup is off in <#"+forumID+">.")
	expect(run(nil, "remove", channel), "has no thread cleanup rule")
}

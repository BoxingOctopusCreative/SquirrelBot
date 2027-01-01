//go:build e2e

package e2e_test

import (
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/BoxingOctopusCreative/SquirrelBot/e2e/harness"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/bwmarrin/discordgo"
)

func saveChannelLocks(t *testing.T, g *harness.Guild, categoryID string, roles ...string) {
	t.Helper()
	status, body := call(t, http.MethodPut, "/api/guilds/"+g.ID+"/channel-locks",
		map[string]any{"enabled": true, "allowedRoleIds": roles, "archiveCategoryId": categoryID}, g.Cookie)
	must(t, status, body, http.StatusOK)
}

// lockReply runs a command in a channel as a moderator who is not an administrator.
func lockReply(t *testing.T, g *harness.Guild, name, channelID string) string {
	t.Helper()
	return lockReplyAs(t, g, name, channelID, g.ModRoleID)
}

func lockReplyAs(t *testing.T, g *harness.Guild, name, channelID, roleID string) string {
	t.Helper()
	interaction := commandInteraction(t, g, name, channelID, &discordgo.Member{
		User: &discordgo.User{ID: harness.GuestUserID, Username: "guest"}, Roles: []string{roleID},
	})
	stack.Bot.HandleInteraction(interaction)
	got, _ := stack.Discord.InteractionContent(interaction.ID)
	return got
}

func wantReply(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Fatalf("reply %q, want %q", got, want)
	}
}

// lockable adds a channel in a category, where a role and a member can post whatever everyone else can do.
func lockable(t *testing.T, g *harness.Guild) (channelID, categoryID, archiveID string) {
	t.Helper()
	categoryID = stack.Discord.AddChannel(g.ID, "", "Projects", int(discordgo.ChannelTypeGuildCategory))
	archiveID = stack.Discord.AddChannel(g.ID, "", "Archive", int(discordgo.ChannelTypeGuildCategory))
	channelID = stack.Discord.AddChildChannel(g.ID, categoryID, "launch")
	stack.Discord.SetOverwrite(channelID, g.MemberRoleID, domain.PermViewChannel|domain.PermSendMessages|domain.PermManageMessages, 0)
	stack.Discord.SetOverwrite(channelID, harness.TargetUserID, domain.PermSendMessages|domain.PermAddReactions, 0)
	saveChannelLocks(t, g, archiveID, g.ModRoleID)
	status, body := call(t, http.MethodPatch, "/api/guilds/"+g.ID,
		map[string]any{"modRoleId": g.ModRoleID, "adminRoleId": g.AdminRoleID, "prefix": "!"}, g.Cookie)
	must(t, status, body, http.StatusOK)
	return channelID, categoryID, archiveID
}

func wantLocked(t *testing.T, g *harness.Guild, channelID string, hidden bool) {
	t.Helper()
	perms := []int64{domain.PermSendMessages, domain.PermAddReactions, domain.PermCreatePublicThreads, domain.PermCreatePrivateThreads, domain.PermSendInThreads}
	if hidden {
		perms = append(perms, domain.PermViewChannel)
	} else if stack.Discord.Denies(channelID, g.ID, domain.PermViewChannel) {
		t.Error("a lock must not hide the channel")
	}
	for _, perm := range perms {
		if !stack.Discord.Denies(channelID, g.ID, perm) {
			t.Errorf("everyone still has %b", perm)
		}
		if stack.Discord.Allows(channelID, g.MemberRoleID, perm) || stack.Discord.Allows(channelID, harness.TargetUserID, perm) {
			t.Errorf("a role or member still has its own %b", perm)
		}
		if !stack.Discord.Allows(channelID, g.ModRoleID, perm) || !stack.Discord.Allows(channelID, harness.BotUserID, perm) {
			t.Errorf("the allowed role and the bot need %b", perm)
		}
	}
}

func wantChannel(t *testing.T, channelID, parentID string, overwrites map[string]string) {
	t.Helper()
	if got := stack.Discord.ParentID(channelID); got != parentID {
		t.Errorf("category %q, want %q", got, parentID)
	}
	if got := stack.Discord.Overwrites(channelID); !maps.Equal(got, overwrites) {
		t.Errorf("permissions %v, want %v", got, overwrites)
	}
}

func TestChannelLockAndUnlock(t *testing.T) {
	g := newGuild(t)
	channelID, categoryID, archiveID := lockable(t, g)
	before := stack.Discord.Overwrites(channelID)

	lockReplyAs(t, g, "lock", channelID, g.MemberRoleID)
	wantChannel(t, channelID, categoryID, before)
	wantReply(t, lockReply(t, g, "unlock", channelID), "have not locked")

	wantReply(t, lockReply(t, g, "lock", channelID), "Locked <#"+channelID+">. Only <@&"+g.ModRoleID+">")
	wantLocked(t, g, channelID, false)
	if !stack.Discord.Allows(channelID, g.MemberRoleID, domain.PermManageMessages) {
		t.Error("a lock should leave other permissions alone")
	}

	// Locking again uses the current roles and still remembers the original permissions.
	saveChannelLocks(t, g, archiveID, g.AdminRoleID)
	wantReply(t, lockReply(t, g, "lock", channelID), "Locked")
	if stack.Discord.Allows(channelID, g.ModRoleID, domain.PermSendMessages) || !stack.Discord.Allows(channelID, g.AdminRoleID, domain.PermSendMessages) {
		t.Error("locking again should apply the new roles")
	}
	wantReply(t, lockReply(t, g, "unarchive", channelID), "locked, not archived")
	wantReply(t, lockReply(t, g, "unlock", channelID), "Unlocked")
	wantChannel(t, channelID, categoryID, before)

	// A channel opened by hand starts over, so a later unlock keeps what was set by hand.
	wantReply(t, lockReply(t, g, "lock", channelID), "Locked")
	stack.Discord.SetOverwrite(channelID, g.ID, domain.PermSendMessages, 0)
	byHand := stack.Discord.Overwrites(channelID)
	wantReply(t, lockReply(t, g, "lock", channelID), "Locked")
	wantReply(t, lockReply(t, g, "unlock", channelID), "Unlocked")
	wantChannel(t, channelID, categoryID, byHand)
}

func TestChannelLockAnotherChannel(t *testing.T) {
	g := newGuild(t)
	channelID, categoryID, _ := lockable(t, g)
	option := &discordgo.ApplicationCommandInteractionDataOption{Name: "channel", Type: discordgo.ApplicationCommandOptionChannel, Value: channelID}
	run := func(name, want string) {
		t.Helper()
		interaction := commandInteraction(t, g, name, g.GeneralChannelID, &discordgo.Member{
			User: &discordgo.User{ID: harness.GuestUserID, Username: "guest"}, Roles: []string{g.ModRoleID},
		}, option)
		stack.Bot.HandleInteraction(interaction)
		got, _ := stack.Discord.InteractionContent(interaction.ID)
		wantReply(t, got, want)
	}
	stack.Discord.SetOverwrite(channelID, g.ID, 0, domain.PermViewChannel)
	run("archive", "a channel you can see")
	stack.Discord.SetOverwrite(channelID, g.ID, 0, 0)
	before := stack.Discord.Overwrites(channelID)
	run("archive", "Archived")
	wantLocked(t, g, channelID, true)
	run("unarchive", "Unarchived")
	wantChannel(t, channelID, categoryID, before)
}

func TestChannelArchiveAndUnarchive(t *testing.T) {
	g := newGuild(t)
	channelID, categoryID, archiveID := lockable(t, g)
	before := stack.Discord.Overwrites(channelID)

	wantReply(t, lockReply(t, g, "archive", channelID), "Archived")
	wantLocked(t, g, channelID, true)
	if got := stack.Discord.ParentID(channelID); got != archiveID {
		t.Fatalf("archived into %q", got)
	}
	wantReply(t, lockReply(t, g, "lock", channelID), "already locked")
	wantReply(t, lockReply(t, g, "unlock", channelID), "Use `/unarchive`")
	wantReply(t, lockReply(t, g, "archive", channelID), "Archived")
	wantReply(t, lockReply(t, g, "unarchive", channelID), "Unarchived")
	wantChannel(t, channelID, categoryID, before)

	// A channel locked before it was archived comes back locked.
	wantReply(t, lockReply(t, g, "lock", channelID), "Locked")
	wantReply(t, lockReply(t, g, "archive", channelID), "Archived")
	wantReply(t, lockReply(t, g, "unarchive", channelID), "still is")
	wantLocked(t, g, channelID, false)
	if got := stack.Discord.ParentID(channelID); got != categoryID {
		t.Fatalf("unarchived into %q", got)
	}
	wantReply(t, lockReply(t, g, "unlock", channelID), "Unlocked")
	wantChannel(t, channelID, categoryID, before)
}

func TestChannelArchiveCategories(t *testing.T) {
	g := newGuild(t)
	channelID, categoryID, archiveID := lockable(t, g)
	before := stack.Discord.Overwrites(channelID)

	saveChannelLocks(t, g, "", g.ModRoleID)
	wantReply(t, lockReply(t, g, "archive", channelID), "No archive category")
	saveChannelLocks(t, g, "123456789012345678", g.ModRoleID)
	wantReply(t, lockReply(t, g, "archive", channelID), "category is gone")
	saveChannelLocks(t, g, archiveID, g.ModRoleID)
	var fill []string
	for range 50 {
		fill = append(fill, stack.Discord.AddChildChannel(g.ID, archiveID, "old"))
	}
	wantReply(t, lockReply(t, g, "archive", channelID), "archive category is full")
	wantChannel(t, channelID, categoryID, before)
	for _, id := range fill {
		stack.Discord.RemoveChannel(id)
	}

	// The category it came from can fill up, or go away, in the meantime.
	wantReply(t, lockReply(t, g, "archive", channelID), "Archived")
	for range 50 {
		stack.Discord.AddChildChannel(g.ID, categoryID, "new")
	}
	wantReply(t, lockReply(t, g, "unarchive", channelID), "Projects is full")
	wantLocked(t, g, channelID, true)
	stack.Discord.RemoveChannel(categoryID)
	wantReply(t, lockReply(t, g, "unarchive", channelID), "old category is gone")
	wantChannel(t, channelID, "", before)

	// A channel with no category and no permissions of its own goes back to exactly that.
	plain := stack.Discord.AddChannel(g.ID, "", "plain", 0)
	wantReply(t, lockReply(t, g, "archive", plain), "Archived")
	wantReply(t, lockReply(t, g, "unarchive", plain), "Unarchived")
	wantChannel(t, plain, "", nil)
}

func TestChannelLockDiscordFailures(t *testing.T) {
	g := newGuild(t)
	channelID, categoryID, _ := lockable(t, g)
	before := stack.Discord.Overwrites(channelID)

	stack.Discord.SetRolePermissions(g.ID, g.BotRoleID, harness.InvitePermissions&^domain.PermCreatePrivateThreads)
	wantReply(t, lockReply(t, g, "lock", channelID), "I need these permissions for that channel: Create Private Threads.")
	stack.Discord.SetRolePermissions(g.ID, g.BotRoleID, harness.InvitePermissions)

	// A refusal leaves nothing behind, and an earlier lock stays as it was.
	stack.Discord.FailChannelEdits(channelID, http.StatusForbidden)
	wantReply(t, lockReply(t, g, "lock", channelID), "Discord refused")
	wantReply(t, lockReply(t, g, "unlock", channelID), "have not locked")
	stack.Discord.FailChannelEdits(channelID, 0)
	wantReply(t, lockReply(t, g, "lock", channelID), "Locked")
	stack.Discord.FailChannelEdits(channelID, http.StatusForbidden)
	wantReply(t, lockReply(t, g, "archive", channelID), "Discord refused")
	wantReply(t, lockReply(t, g, "unlock", channelID), "Discord refused")
	stack.Discord.FailChannelEdits(channelID, 0)
	wantReply(t, lockReply(t, g, "unlock", channelID), "Unlocked")
	wantChannel(t, channelID, categoryID, before)

	// Discord made the change but its answer got lost. The original state is still known.
	stack.Discord.FailChannelEdits(channelID, http.StatusInternalServerError)
	wantReply(t, lockReply(t, g, "archive", channelID), "did not confirm")
	stack.Discord.FailChannelEdits(channelID, 0)
	wantLocked(t, g, channelID, true)
	wantReply(t, lockReply(t, g, "unarchive", channelID), "Unarchived")
	wantChannel(t, channelID, categoryID, before)
}

func TestChannelLockRefusals(t *testing.T) {
	g := newGuild(t)
	lockable(t, g)
	voice := stack.Discord.AddChannel(g.ID, "", "voice", int(discordgo.ChannelTypeGuildVoice))
	wantReply(t, lockReply(t, g, "lock", voice), "text channels")

	status, body := call(t, http.MethodPut, "/api/guilds/"+g.ID+"/channel-locks", map[string]any{"enabled": false}, g.Cookie)
	must(t, status, body, http.StatusOK)
	wantReply(t, lockReply(t, g, "lock", g.GeneralChannelID), "Channel locks are off")
}

func TestChannelLockSettings(t *testing.T) {
	g := newGuild(t)
	path := "/api/guilds/" + g.ID + "/channel-locks"
	for name, bad := range map[string]map[string]any{
		"everyone":     {"allowedRoleIds": []string{g.ID}},
		"bad role":     {"allowedRoleIds": []string{"nope"}},
		"bad category": {"archiveCategoryId": "nope"},
	} {
		if status, _ := call(t, http.MethodPut, path, bad, g.Cookie); status != http.StatusBadRequest {
			t.Errorf("%s: status %d", name, status)
		}
	}
	status, body := call(t, http.MethodPut, path, map[string]any{"enabled": true}, g.GuestCookie)
	must(t, status, body, http.StatusForbidden)

	saveChannelLocks(t, g, g.GeneralChannelID, g.ModRoleID)
	status, body = call(t, http.MethodGet, "/api/guilds/"+g.ID, nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	saved := asMap(t, body)["channelLocks"].(map[string]any)
	if saved["enabled"] != true || saved["archiveCategoryId"] != g.GeneralChannelID || saved["allowedRoleIds"].([]any)[0] != g.ModRoleID {
		t.Fatalf("saved %v", saved)
	}
}

//go:build e2e

package e2e_test

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/BoxingOctopusCreative/SquirrelBot/e2e/harness"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/discordmock"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/bwmarrin/discordgo"
)

const muteMate = "444444444444444481"

var talkPerms = []int64{
	domain.PermSendMessages, domain.PermAddReactions, domain.PermCreatePublicThreads,
	domain.PermCreatePrivateThreads, domain.PermSendInThreads,
}

type muteFixture struct {
	g *harness.Guild
	// open has no rules of its own. In loud, a role and the target can talk whatever
	// everyone else can do.
	open, loud, archive, role string
}

func newMutes(t *testing.T) muteFixture {
	t.Helper()
	g := newGuild(t)
	f := muteFixture{g: g, open: g.GeneralChannelID}
	f.loud, _, f.archive = lockable(t, g)
	status, body := call(t, http.MethodPost, "/api/guilds/"+g.ID+"/roles", map[string]any{"name": "Muted"}, g.Cookie)
	if status != http.StatusOK && status != http.StatusCreated {
		t.Fatalf("create role %d %s", status, body)
	}
	f.role = asMap(t, body)["id"].(string)
	stack.Discord.AddRole(g.ID, f.role, "Muted", 5, false)
	stack.Discord.AddMember(g.ID, discordmock.Member{ID: muteMate, Username: "maple", Roles: []string{g.MemberRoleID}})
	f.save(t, true, f.role)
	return f
}

func (f muteFixture) save(t *testing.T, enabled bool, role string) {
	t.Helper()
	status, body := call(t, http.MethodPut, "/api/guilds/"+f.g.ID+"/mutes", map[string]any{"enabled": enabled, "roleId": role}, f.g.Cookie)
	must(t, status, body, http.StatusOK)
	if enabled && role != "" {
		waitUntil(t, func() bool { return f.roleDenied(f.open, role) && f.roleDenied(f.loud, role) })
	}
}

func (f muteFixture) roleDenied(channelID, role string) bool {
	return stack.Discord.Denies(channelID, role, domain.ChannelLockPerms)
}

func namedUser(name, id string) *discordgo.ApplicationCommandInteractionDataOption {
	option := userOption(id)
	option.Name = name
	return option
}

func channelOption(id string) *discordgo.ApplicationCommandInteractionDataOption {
	return &discordgo.ApplicationCommandInteractionDataOption{Name: "channel", Type: discordgo.ApplicationCommandOptionChannel, Value: id}
}

func (f muteFixture) run(t *testing.T, name string, options ...*discordgo.ApplicationCommandInteractionDataOption) string {
	t.Helper()
	if name == "mute" {
		options = append(options, stringOption("reason", "Spamming"))
	}
	interaction := commandInteraction(t, f.g, name, f.open, &discordgo.Member{
		User: &discordgo.User{ID: harness.GuestUserID, Username: "guest"}, Roles: []string{f.g.ModRoleID},
	}, options...)
	stack.Bot.HandleInteraction(interaction)
	got, _ := stack.Discord.InteractionContent(interaction.ID)
	return got
}

// canTalk works out a member's permissions the way Discord documents them, apart from the
// code under test.
func (f muteFixture) canTalk(channelID, userID string) bool {
	member, ok := stack.Discord.Member(f.g.ID, userID)
	if !ok {
		return false
	}
	for _, perm := range talkPerms {
		can := true
		if stack.Discord.Denies(channelID, f.g.ID, perm) {
			can = false
		}
		if stack.Discord.Allows(channelID, f.g.ID, perm) {
			can = true
		}
		allowed := false
		for _, role := range member.Roles {
			if stack.Discord.Denies(channelID, role, perm) {
				can = false
			}
			allowed = allowed || stack.Discord.Allows(channelID, role, perm)
		}
		can = can || allowed
		if stack.Discord.Denies(channelID, userID, perm) {
			can = false
		}
		if stack.Discord.Allows(channelID, userID, perm) {
			can = true
		}
		if can {
			return true
		}
	}
	return false
}

func (f muteFixture) want(t *testing.T, step, userID string, openTalk, loudTalk bool) {
	t.Helper()
	if got := f.canTalk(f.open, userID); got != openTalk {
		t.Errorf("%s: can talk in the open channel: %v", step, got)
	}
	if got := f.canTalk(f.loud, userID); got != loudTalk {
		t.Errorf("%s: can talk in the loud channel: %v", step, got)
	}
}

func (f muteFixture) hasRole(userID string) bool {
	member, _ := stack.Discord.Member(f.g.ID, userID)
	return containsRole(member.Roles, f.role)
}

func (f muteFixture) expire(t *testing.T, channelID string) {
	t.Helper()
	if err := stack.MakeMutesDue(context.Background(), f.g.ID, channelID); err != nil {
		t.Fatal(err)
	}
	stack.Bot.RunDueMutes(context.Background())
}

// recheck runs the scheduler as if the wait before the next try were over.
func (f muteFixture) recheck(t *testing.T) {
	t.Helper()
	if err := stack.MakeMuteChecksDue(context.Background(), f.g.ID); err != nil {
		t.Fatal(err)
	}
	stack.Bot.RunDueMutes(context.Background())
}

func (f muteFixture) wantNothingSaved(t *testing.T) {
	t.Helper()
	mutes, priors, err := stack.MuteRows(context.Background(), f.g.ID)
	if err != nil || mutes != 0 || priors != 0 {
		t.Errorf("%d mutes and %d saved permissions left: %v", mutes, priors, err)
	}
}

func sameOverwrites(t *testing.T, step, channelID string, before map[string]string) {
	t.Helper()
	if got := stack.Discord.Overwrites(channelID); !maps.Equal(got, before) {
		t.Errorf("%s: permissions %v, want %v", step, got, before)
	}
}

func TestMuteBeatsOtherPermissions(t *testing.T) {
	f := newMutes(t)
	target := harness.TargetUserID
	before := stack.Discord.Overwrites(f.loud)
	f.want(t, "before", target, true, true)

	reply := f.run(t, "mute", userOption(target))
	wantReply(t, reply, "Muted across the server until someone runs `/unmute`")
	wantReply(t, reply, "case #")
	f.want(t, "muted", target, false, false)
	f.want(t, "someone else", muteMate, true, true)
	if !f.hasRole(target) {
		t.Error("the Muted role was not given")
	}
	if stack.Discord.Denies(f.open, target, domain.PermSendMessages) {
		t.Error("the role is enough in an open channel, so the member should not get a rule there")
	}

	// A role gained later can't be a way around it.
	side := stack.Discord.AddChannel(f.g.ID, "", "side", int(discordgo.ChannelTypeGuildText))
	stack.Discord.AddRole(f.g.ID, "555555555555555594", "Regulars", 4, false)
	stack.Discord.SetOverwrite(side, "555555555555555594", domain.PermSendMessages, 0)
	member, _ := stack.Discord.Member(f.g.ID, target)
	member.Roles = append(member.Roles, "555555555555555594")
	stack.Discord.AddMember(f.g.ID, member)
	stack.Bot.HandleMemberUpdate(&discordgo.GuildMemberUpdate{Member: &discordgo.Member{
		GuildID: f.g.ID, User: &discordgo.User{ID: target}, Roles: member.Roles,
	}})
	waitUntil(t, func() bool { return !f.canTalk(side, target) })

	wantReply(t, f.run(t, "unmute", userOption(target)), "Ended the mute across the server")
	f.want(t, "unmuted", target, true, true)
	sameOverwrites(t, "unmuted", f.loud, before)
	if f.hasRole(target) {
		t.Error("the Muted role was not taken back")
	}
	f.wantNothingSaved(t)
	wantReply(t, f.run(t, "unmute", userOption(target)), "They are not muted.")
}

func TestMuteScopesAreSeparate(t *testing.T) {
	target := harness.TargetUserID
	for _, serverFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("server ends first %v", serverFirst), func(t *testing.T) {
			f := newMutes(t)
			before := stack.Discord.Overwrites(f.loud)
			wantReply(t, f.run(t, "mute", userOption(target), channelOption(f.loud)), "Muted in <#"+f.loud+">")
			f.want(t, "channel mute", target, true, false)
			if f.hasRole(target) {
				t.Error("a channel mute must not give the Muted role")
			}
			wantReply(t, f.run(t, "unmute", userOption(target)), "They are muted in <#"+f.loud+">")
			wantReply(t, f.run(t, "mute", userOption(target)), "also muted in <#"+f.loud+">")
			f.want(t, "both", target, false, false)

			if serverFirst {
				wantReply(t, f.run(t, "unmute", userOption(target)), "**still muted** in <#"+f.loud+">")
				f.want(t, "channel left", target, true, false)
				f.run(t, "unmute", userOption(target), channelOption(f.loud))
			} else {
				wantReply(t, f.run(t, "unmute", userOption(target), channelOption(f.loud)), "**still muted** across the server")
				f.want(t, "server left", target, false, false)
				f.run(t, "unmute", userOption(target))
			}
			f.want(t, "neither", target, true, true)
			sameOverwrites(t, "neither", f.loud, before)
			f.wantNothingSaved(t)
		})
	}
}

func TestMuteThroughLocks(t *testing.T) {
	target := harness.TargetUserID
	for _, scope := range []string{"server", "channel"} {
		for _, closing := range [][2]string{{"lock", "unlock"}, {"archive", "unarchive"}} {
			t.Run(scope+" "+closing[0], func(t *testing.T) {
				f := newMutes(t)
				// A mute has to hold for someone with a role a lock leaves out.
				stack.Discord.AddMember(f.g.ID, discordmock.Member{ID: target, Username: "target", Roles: []string{f.g.MemberRoleID}})
				saveChannelLocks(t, f.g, f.archive, f.g.ModRoleID, f.g.MemberRoleID)
				before := stack.Discord.Overwrites(f.loud)
				mute := func(name string) {
					t.Helper()
					options := []*discordgo.ApplicationCommandInteractionDataOption{userOption(target)}
					if scope == "channel" {
						options = append(options, channelOption(f.loud))
					}
					if reply := f.run(t, name, options...); strings.Contains(reply, "**Not") {
						t.Fatalf("%s: %q", name, reply)
					}
				}
				wantTalk := func(step string, want bool) {
					t.Helper()
					if got := f.canTalk(f.loud, target); got != want {
						t.Errorf("%s: can talk %v", step, got)
					}
				}
				move := func(name string) {
					t.Helper()
					if reply := lockReply(t, f.g, name, f.loud); !strings.Contains(reply, "ed <#") {
						t.Fatalf("%s: %q", name, reply)
					}
				}

				mute("mute")
				move(closing[0])
				wantTalk("muted then closed", false)
				move(closing[1])
				wantTalk("opened while muted", false)
				mute("unmute")
				sameOverwrites(t, "mute around a lock", f.loud, before)

				mute("mute")
				move(closing[0])
				mute("unmute")
				wantTalk("unmuted while closed", true)
				move(closing[1])
				sameOverwrites(t, "unmuted while closed", f.loud, before)

				move(closing[0])
				closed := stack.Discord.Overwrites(f.loud)
				mute("mute")
				wantTalk("muted while closed", false)
				move(closing[1])
				wantTalk("muted while closed, then opened", false)
				mute("unmute")
				sameOverwrites(t, "muted while closed", f.loud, before)

				move(closing[0])
				mute("mute")
				mute("unmute")
				sameOverwrites(t, "mute inside a lock", f.loud, closed)
				move(closing[1])
				sameOverwrites(t, "mute inside a lock, then opened", f.loud, before)
				f.wantNothingSaved(t)
			})
		}
	}
}

func TestMuteExpiry(t *testing.T) {
	f := newMutes(t)
	target := harness.TargetUserID
	modLog := stack.Discord.AddChannel(f.g.ID, "", "mod-log", int(discordgo.ChannelTypeGuildText))
	status, body := call(t, http.MethodPatch, "/api/guilds/"+f.g.ID, map[string]any{
		"modRoleId": f.g.ModRoleID, "adminRoleId": f.g.AdminRoleID, "modLogChannelId": modLog, "prefix": "!",
	}, f.g.Cookie)
	must(t, status, body, http.StatusOK)
	before := stack.Discord.Overwrites(f.loud)
	hour, day := stringOption("duration", "1h"), stringOption("duration", "1d")

	wantReply(t, f.run(t, "mute", userOption(target), stringOption("duration", "30s")), "at least 1 minute")
	wantReply(t, f.run(t, "mute", userOption(target), hour), "until <t:")
	told := false
	for _, dm := range stack.Discord.DMs(target) {
		told = told || strings.Contains(dm.Content, "muted you across this server until <t:")
	}
	if !told {
		t.Error("the member was not told when it ends")
	}
	f.run(t, "mute", userOption(target), channelOption(f.loud), day)
	f.expire(t, "")
	f.want(t, "server mute ran out", target, true, false)
	logs := len(stack.Discord.Messages(modLog))
	stack.Bot.RunDueMutes(context.Background())
	if again := len(stack.Discord.Messages(modLog)); again != logs || logs != 3 {
		t.Errorf("%d then %d mod log posts, want 3", logs, again)
	}

	// Expiry while the channel is closed.
	wantReply(t, lockReply(t, f.g, "lock", f.loud), "Locked")
	f.expire(t, f.loud)
	wantReply(t, lockReply(t, f.g, "unlock", f.loud), "Unlocked")
	sameOverwrites(t, "ran out while locked", f.loud, before)
	f.wantNothingSaved(t)

	// A new mute replaces the old end time, and the old one can't end it.
	f.run(t, "mute", userOption(target), hour)
	wantReply(t, f.run(t, "mute", userOption(target)), "already muted until <t:")
	if err := stack.MakeMutesDue(context.Background(), f.g.ID, ""); err == nil {
		t.Error("the old end time is still there")
	}
	stack.Bot.RunDueMutes(context.Background())
	f.want(t, "muted again with no end", target, false, false)
	f.run(t, "unmute", userOption(target))
	f.run(t, "mute", userOption(target), day)
	f.want(t, "muted after an unmute", target, false, false)
	f.expire(t, "")
	sameOverwrites(t, "over", f.loud, before)
	f.wantNothingSaved(t)
}

func TestMuteKeepsTryingToEnd(t *testing.T) {
	f := newMutes(t)
	target := harness.TargetUserID
	before := stack.Discord.Overwrites(f.loud)
	hour := stringOption("duration", "1h")

	f.run(t, "mute", userOption(target), hour)
	stack.Discord.FailRoleChanges(f.g.ID, http.StatusInternalServerError)
	stack.Discord.FailChannelEdits(f.loud, http.StatusForbidden)
	f.expire(t, "")
	f.recheck(t)
	if !f.hasRole(target) {
		t.Fatal("Discord should have refused to take the role")
	}
	stack.Discord.FailRoleChanges(f.g.ID, 0)
	stack.Discord.FailChannelEdits(f.loud, 0)
	f.recheck(t)
	f.want(t, "Discord is back", target, true, true)
	sameOverwrites(t, "Discord is back", f.loud, before)
	f.wantNothingSaved(t)

	// Discord makes the change but the answer gets lost.
	stack.Discord.FailChannelEdits(f.loud, http.StatusInternalServerError)
	f.run(t, "mute", userOption(target))
	lockReply(t, f.g, "lock", f.loud)
	f.run(t, "unmute", userOption(target))
	stack.Discord.FailChannelEdits(f.loud, 0)
	f.recheck(t)
	wantReply(t, lockReply(t, f.g, "unlock", f.loud), "Unlocked")
	sameOverwrites(t, "lost answers", f.loud, before)
	f.wantNothingSaved(t)
}

func TestMuteLeaveAndRejoin(t *testing.T) {
	f := newMutes(t)
	target := harness.TargetUserID
	before := stack.Discord.Overwrites(f.loud)
	rejoin := func() {
		stack.Discord.AddMember(f.g.ID, discordmock.Member{ID: target, Username: "target", Roles: []string{f.g.MemberRoleID}})
		stack.Bot.HandleMemberAdd(&discordgo.GuildMemberAdd{Member: &discordgo.Member{
			GuildID: f.g.ID, User: &discordgo.User{ID: target, Username: "target"},
		}})
	}
	hour := stringOption("duration", "1h")
	f.run(t, "mute", userOption(target), hour)
	f.run(t, "mute", userOption(target), channelOption(f.open), hour)
	stack.Discord.RemoveMember(f.g.ID, target)
	stack.Bot.RunDueMutes(context.Background())
	rejoin()
	waitUntil(t, func() bool { return f.hasRole(target) && !f.canTalk(f.open, target) && !f.canTalk(f.loud, target) })

	// The original end time still counts after coming back.
	f.expire(t, "")
	f.want(t, "server mute over", target, false, true)

	stack.Discord.RemoveMember(f.g.ID, target)
	f.expire(t, f.open)
	rejoin()
	stack.Bot.RunDueMutes(context.Background())
	f.want(t, "back after the end", target, true, true)
	sameOverwrites(t, "back after the end", f.loud, before)
	f.wantNothingSaved(t)

	// A member who left can be unmuted.
	f.run(t, "mute", userOption(target))
	stack.Discord.RemoveMember(f.g.ID, target)
	wantReply(t, f.run(t, "unmute", userOption(target)), "Ended the mute")
	rejoin()
	f.want(t, "unmuted while away", target, true, true)
	f.wantNothingSaved(t)
}

func TestMuteSeveralMembers(t *testing.T) {
	f := newMutes(t)
	stack.Discord.AddRole(f.g.ID, "555555555555555591", "Keepers", 4, false)
	stack.Discord.SetRolePermissions(f.g.ID, "555555555555555591", domain.PermAdministrator)
	admin := "444444444444444482"
	stack.Discord.AddMember(f.g.ID, discordmock.Member{ID: admin, Username: "oak", Roles: []string{"555555555555555591"}})

	reply := f.run(t, "mute", userOption(harness.TargetUserID), namedUser("user2", admin), namedUser("user3", muteMate), namedUser("user4", harness.UserID), namedUser("user5", muteMate))
	done, failed, ok := strings.Cut(reply, "**Not muted**")
	if !ok || strings.Count(done, "<@"+muteMate+">") != 1 || !strings.Contains(done, "<@"+harness.TargetUserID+">") ||
		!strings.Contains(failed, "<@"+admin+">: They are an administrator") || !strings.Contains(failed, "<@"+harness.UserID+">") {
		t.Fatalf("reply %q", reply)
	}
	f.want(t, "first", harness.TargetUserID, false, false)
	f.want(t, "third", muteMate, false, false)
	if f.hasRole(admin) || f.hasRole(harness.UserID) {
		t.Error("a refused member got the Muted role")
	}
	_, body := call(t, http.MethodGet, "/api/guilds/"+f.g.ID+"/cases", nil, f.g.Cookie)
	if got := strings.Count(string(body), `"action":"mute"`); got != 2 {
		t.Errorf("%d cases, want 2", got)
	}
	reply = f.run(t, "unmute", userOption(harness.TargetUserID), namedUser("user2", muteMate), namedUser("user3", admin))
	wantReply(t, reply, "**Not unmuted**")
	f.want(t, "third unmuted", muteMate, true, true)
}

func TestMuteReportsChannelsItCannotEdit(t *testing.T) {
	f := newMutes(t)
	target := harness.TargetUserID
	stack.Discord.FailChannelEdits(f.loud, http.StatusForbidden)
	reply := f.run(t, "mute", userOption(target), channelOption(f.loud))
	wantReply(t, reply, "**Not muted**")
	wantReply(t, reply, "could not change permissions in that channel")
	f.run(t, "unmute", userOption(target), channelOption(f.loud))
	wantReply(t, f.run(t, "mute", userOption(target)), "**can still talk in <#"+f.loud+">**")
	f.want(t, "partly muted", target, false, true)
	stack.Discord.FailChannelEdits(f.loud, 0)
	f.recheck(t)
	f.want(t, "permissions fixed", target, false, false)

	stack.Discord.FailRoleChanges(f.g.ID, http.StatusForbidden)
	wantReply(t, f.run(t, "mute", userOption(muteMate)), "**Not muted**")
	stack.Discord.FailRoleChanges(f.g.ID, 0)
	f.want(t, "role refused", muteMate, true, true)
}

func TestMuteNewAndDeletedChannels(t *testing.T) {
	f := newMutes(t)
	target := harness.TargetUserID
	f.run(t, "mute", userOption(target))

	added := stack.Discord.AddChannel(f.g.ID, "", "fresh", int(discordgo.ChannelTypeGuildText))
	stack.Discord.SetOverwrite(added, f.g.MemberRoleID, domain.PermSendMessages, 0)
	channel := &discordgo.Channel{ID: added, GuildID: f.g.ID, Type: discordgo.ChannelTypeGuildText, PermissionOverwrites: []*discordgo.PermissionOverwrite{
		{ID: f.g.MemberRoleID, Type: discordgo.PermissionOverwriteTypeRole, Allow: domain.PermSendMessages},
	}}
	stack.Bot.HandleChannelCreate(&discordgo.ChannelCreate{Channel: channel})
	if f.canTalk(added, target) || !f.canTalk(added, muteMate) {
		t.Error("a new channel does not hold the mute")
	}
	// Someone edits the channel by hand and drops the rule.
	stack.Discord.SetOverwrite(added, target, domain.PermSendMessages, 0)
	channel.PermissionOverwrites = append(channel.PermissionOverwrites, &discordgo.PermissionOverwrite{
		ID: target, Type: discordgo.PermissionOverwriteTypeMember, Allow: domain.PermSendMessages,
	})
	stack.Bot.HandleChannelUpdate(&discordgo.ChannelUpdate{Channel: channel})
	if f.canTalk(added, target) {
		t.Error("an edited channel does not hold the mute")
	}
	f.run(t, "unmute", userOption(target))
	if !stack.Discord.Allows(added, target, domain.PermSendMessages) {
		t.Error("unmute dropped the permission given by hand")
	}

	f.run(t, "mute", userOption(target), channelOption(added))
	stack.Discord.RemoveChannel(added)
	stack.Bot.HandleChannelDelete(&discordgo.ChannelDelete{Channel: &discordgo.Channel{ID: added, GuildID: f.g.ID}})
	f.wantNothingSaved(t)

	// Without the Muted role, each muted member gets a rule instead.
	f.run(t, "mute", userOption(target))
	stack.Discord.RemoveRole(f.g.ID, f.role)
	stack.Bot.HandleRoleDelete(&discordgo.GuildRoleDelete{GuildID: f.g.ID, RoleID: f.role})
	f.recheck(t)
	f.want(t, "role deleted", target, false, false)
	f.run(t, "unmute", userOption(target))
	f.want(t, "role deleted, then unmuted", target, true, true)
}

func TestMuteInTicketsAndIntroductions(t *testing.T) {
	f := newMutes(t)
	target, base := harness.TargetUserID, "/api/guilds/"+f.g.ID
	member := &discordgo.Member{User: &discordgo.User{ID: target, Username: "target"}, Roles: []string{f.g.MemberRoleID}}
	f.run(t, "mute", userOption(target))

	status, body := call(t, http.MethodPut, base+"/introductions", map[string]any{
		"enabled": true, "channelName": "hello", "template": `{{ "Name" | ask: "name" }}`,
	}, f.g.Cookie)
	must(t, status, body, http.StatusOK)
	intro := asMap(t, body)["channelId"].(string)
	if f.canTalk(intro, target) {
		t.Error("can talk in the introductions channel")
	}
	click := componentInteraction(t, f.g, domain.IntroCustomID("open", ""), intro, member)
	stack.Bot.HandleInteraction(click)
	got, _ := stack.Discord.InteractionContent(click.ID)
	wantReply(t, got, "You are muted")

	status, body = call(t, http.MethodPost, base+"/confessions/rooms", map[string]any{
		"name": "General", "reviewChannelId": f.loud, "channelId": f.open,
	}, f.g.Cookie)
	must(t, status, body, http.StatusCreated)
	status, body = call(t, http.MethodPut, base+"/confessions", map[string]any{"enabled": true}, f.g.Cookie)
	must(t, status, body, http.StatusOK)
	confession := commandInteraction(t, f.g, "confession", f.open, member, stringOption("text", "I am loud"))
	stack.Bot.HandleInteraction(confession)
	got, _ = stack.Discord.InteractionContent(confession.ID)
	wantReply(t, got, "You are muted")

	category := stack.Discord.AddChannel(f.g.ID, "", "Tickets", int(discordgo.ChannelTypeGuildCategory))
	status, body = call(t, http.MethodPut, base+"/tickets", map[string]any{
		"enabled": true, "panelChannelId": f.open, "panelTitle": "Help", "panelBody": "Ask.",
		"channels": []any{ticketChannel(0, "Help", "Questions", category, f.g.ModRoleID, f.g.AnnounceChannelID)},
	}, f.g.Cookie)
	must(t, status, body, http.StatusOK)
	lane := int64(asMap(t, body)["channels"].([]any)[0].(map[string]any)["id"].(float64))
	openLane(t, f.g, member, lane, "Hello", "I was muted.")
	_, body = call(t, http.MethodGet, base+"/tickets", nil, f.g.Cookie)
	ticket := asMap(t, body)["open"].([]any)[0].(map[string]any)["channelId"].(string)
	if f.canTalk(ticket, target) {
		t.Error("can talk in their own ticket")
	}
	f.run(t, "unmute", userOption(target))
	if !f.canTalk(ticket, target) || !stack.Discord.Allows(ticket, target, domain.PermViewChannel|domain.PermSendMessages) {
		t.Error("unmute did not give the ticket back")
	}
}

func TestMuteSettings(t *testing.T) {
	f := newMutes(t)
	path := "/api/guilds/" + f.g.ID + "/mutes"
	stack.Discord.AddRole(f.g.ID, "555555555555555592", "Integration", 3, true)
	for name, role := range map[string]string{
		"everyone": f.g.ID, "not an id": "nope", "mod role": f.g.ModRoleID,
		"missing": "555555555555555599", "integration": "555555555555555592",
	} {
		if status, body := call(t, http.MethodPut, path, map[string]any{"enabled": true, "roleId": role}, f.g.Cookie); status != http.StatusBadRequest {
			t.Errorf("%s: status %d %s", name, status, body)
		}
	}
	status, body := call(t, http.MethodPut, "/api/guilds/"+f.g.ID+"/channel-locks", map[string]any{"allowedRoleIds": []string{f.role}}, f.g.Cookie)
	must(t, status, body, http.StatusBadRequest)
	status, body = call(t, http.MethodPut, path, map[string]any{"enabled": true}, f.g.GuestCookie)
	must(t, status, body, http.StatusForbidden)

	f.run(t, "mute", userOption(harness.TargetUserID))
	f.save(t, false, f.role)
	wantReply(t, f.run(t, "mute", userOption(muteMate)), "Mutes are off")
	f.want(t, "turned off", harness.TargetUserID, false, false)
	wantReply(t, f.run(t, "unmute", userOption(harness.TargetUserID)), "Ended the mute")

	f.save(t, true, "")
	wantReply(t, f.run(t, "mute", userOption(muteMate)), "No Muted role is chosen")
	wantReply(t, f.run(t, "mute", userOption(muteMate), channelOption(f.open)), "Muted in <#")
}

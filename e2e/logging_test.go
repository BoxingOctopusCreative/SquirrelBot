//go:build e2e

package e2e_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/BoxingOctopusCreative/SquirrelBot/e2e/harness"
	"github.com/bwmarrin/discordgo"
)

func TestDeleteLogUsesPersistedMessageCache(t *testing.T) {
	g := newGuild(t)
	guild := "/api/guilds/" + g.ID
	logChannelID := "777777777777777799"
	stack.Discord.AddChannel(g.ID, logChannelID, "mod-log", int(discordgo.ChannelTypeGuildText))
	t.Cleanup(func() { stack.Discord.RemoveChannel(logChannelID) })

	status, body := call(t, http.MethodPut, guild+"/logging", map[string]any{
		"enabled":       true,
		"channelId":     logChannelID,
		"messageDelete": true,
		"messageEdit":   true,
	}, g.Cookie)
	must(t, status, body, http.StatusOK)

	msgID := "999000111222333444"
	botMsgID := "999000111222333445"

	stack.Bot.HandleMessage(&discordgo.MessageCreate{
		Message: &discordgo.Message{
			ID:        msgID,
			GuildID:   g.ID,
			ChannelID: g.GeneralChannelID,
			Author:    &discordgo.User{ID: harness.TargetUserID, Username: harness.TargetUsername},
			Content:   "cached before restart",
		},
	})
	stack.Bot.HandleMessage(&discordgo.MessageCreate{
		Message: &discordgo.Message{
			ID:        botMsgID,
			GuildID:   g.ID,
			ChannelID: g.GeneralChannelID,
			Author:    &discordgo.User{ID: harness.BotUserID, Username: "squirrelbot", Bot: true},
			Content:   "bot announcement",
		},
	})

	// Delete with BeforeDelete == nil to simulate a post-restart cache miss.
	stack.Bot.HandleMessageDelete(&discordgo.MessageDelete{
		Message: &discordgo.Message{
			ID:        msgID,
			GuildID:   g.ID,
			ChannelID: g.GeneralChannelID,
		},
	})
	stack.Bot.HandleMessageDelete(&discordgo.MessageDelete{
		Message: &discordgo.Message{
			ID:        botMsgID,
			GuildID:   g.ID,
			ChannelID: g.GeneralChannelID,
		},
	})

	msgs := stack.Discord.Messages(logChannelID)
	if len(msgs) != 1 {
		t.Fatalf("expected 1 delete log (skipping bot message), got %d", len(msgs))
	}
	content := msgs[0].Content
	if !strings.Contains(content, "<@"+harness.TargetUserID+">") {
		t.Fatalf("expected author mention in log, got %q", content)
	}
	if !strings.Contains(content, "cached before restart") {
		t.Fatalf("expected cached content in log, got %q", content)
	}
}

func TestMessageCopiesKeptOnlyForLogs(t *testing.T) {
	g := newGuild(t)
	guild := "/api/guilds/" + g.ID
	logChannelID := "777777777777777798"
	stack.Discord.AddChannel(g.ID, logChannelID, "mod-log", int(discordgo.ChannelTypeGuildText))
	t.Cleanup(func() { stack.Discord.RemoveChannel(logChannelID) })

	say := func(id, content string) {
		stack.Bot.HandleMessage(&discordgo.MessageCreate{Message: &discordgo.Message{
			ID: id, GuildID: g.ID, ChannelID: g.GeneralChannelID, Content: content,
			Author: &discordgo.User{ID: "444444444444444453", Username: "pebble"},
			Member: &discordgo.Member{Roles: []string{g.MemberRoleID}},
		}})
	}
	saved := func(when string, want int) {
		t.Helper()
		got, err := stack.SavedMessages(context.Background(), g.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s: %d copies saved, want %d", when, got, want)
		}
	}
	logging := func(enabled bool, channel string, deletes, edits bool) {
		t.Helper()
		status, body := call(t, http.MethodPut, guild+"/logging", map[string]any{
			"enabled": enabled, "channelId": channel, "messageDelete": deletes, "messageEdit": edits, "memberJoin": true,
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
	}
	modLog := func(channel string) {
		t.Helper()
		status, body := call(t, http.MethodPatch, guild, map[string]any{
			"modLogChannelId": channel, "prefix": "!",
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
	}

	say("999000111222333501", "nowhere to log")
	saved("new server with no log channel", 0)

	modLog(logChannelID)
	say("999000111222333502", "mod log only")
	saved("mod log set, logging never saved", 1)
	modLog("")
	saved("mod log cleared", 0)

	logging(true, logChannelID, true, false)
	say("999000111222333503", "delete log on")
	saved("delete log on", 1)
	logging(true, logChannelID, false, true)
	saved("edit log on", 1)
	logging(true, logChannelID, false, false)
	saved("only member logs on", 0)
	say("999000111222333504", "member logs only")
	saved("message with only member logs on", 0)

	logging(true, logChannelID, true, true)
	say("999000111222333505", "logging on")
	saved("logging on", 1)
	logging(false, logChannelID, true, true)
	saved("logging turned off", 0)
	say("999000111222333506", "logging off")
	saved("message with logging off", 0)
}

func TestBotRemovedMessageDropsItsCopy(t *testing.T) {
	g := newGuild(t)
	guild := "/api/guilds/" + g.ID
	logChannelID := "777777777777777797"
	stack.Discord.AddChannel(g.ID, logChannelID, "mod-log", int(discordgo.ChannelTypeGuildText))
	t.Cleanup(func() { stack.Discord.RemoveChannel(logChannelID) })
	status, body := call(t, http.MethodPut, guild+"/logging", map[string]any{
		"enabled": true, "channelId": logChannelID, "messageDelete": true, "messageEdit": true,
	}, g.Cookie)
	must(t, status, body, http.StatusOK)
	status, body = call(t, http.MethodPut, guild+"/automod", map[string]any{
		"enabled": true, "blockInvites": true, "action": "delete", "timeoutSeconds": 600,
	}, g.Cookie)
	must(t, status, body, http.StatusOK)

	const messageID = "999000111222333511"
	stack.Bot.HandleMessage(&discordgo.MessageCreate{Message: &discordgo.Message{
		ID: messageID, GuildID: g.ID, ChannelID: g.GeneralChannelID, Content: "come to discord.gg/acorns",
		Author: &discordgo.User{ID: "444444444444444453", Username: "pebble"},
		Member: &discordgo.Member{Roles: []string{g.MemberRoleID}},
	}})
	if n, err := stack.SavedMessages(context.Background(), g.ID); err != nil || n != 1 {
		t.Fatalf("copies before the delete event: %d, %v", n, err)
	}
	stack.Bot.HandleMessageDelete(&discordgo.MessageDelete{Message: &discordgo.Message{
		ID: messageID, GuildID: g.ID, ChannelID: g.GeneralChannelID,
	}})
	if n, err := stack.SavedMessages(context.Background(), g.ID); err != nil || n != 0 {
		t.Fatalf("copies after the delete event: %d, %v", n, err)
	}
	for _, message := range stack.Discord.Messages(logChannelID) {
		if strings.Contains(message.Content, "Message deleted") {
			t.Fatalf("the bot's own delete was logged: %q", message.Content)
		}
	}
}

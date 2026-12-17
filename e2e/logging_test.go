//go:build e2e

package e2e_test

import (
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

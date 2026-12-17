//go:build e2e

package e2e_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/e2e/harness"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/discordmock"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/bwmarrin/discordgo"
)

func waitUntil(t *testing.T, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if done() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("timed out waiting for automod")
}

func postMember(t *testing.T, g *harness.Guild, content string) string {
	t.Helper()
	messageID := stack.Discord.AddMessage(g.GeneralChannelID, "444444444444444453", content)
	stack.Bot.HandleMessage(&discordgo.MessageCreate{Message: &discordgo.Message{
		ID: messageID, GuildID: g.ID, ChannelID: g.GeneralChannelID,
		Content: content,
		Author:  &discordgo.User{ID: "444444444444444453", Username: "pebble"},
		Member:  &discordgo.Member{Roles: []string{g.MemberRoleID}},
	}})
	return messageID
}

func messagePresent(g *harness.Guild, id string) bool {
	for _, message := range stack.Discord.Messages(g.GeneralChannelID) {
		if message.ID == id {
			return true
		}
	}
	return false
}

func setPrefix(t *testing.T, g *harness.Guild, prefix string) {
	t.Helper()
	status, body := call(t, http.MethodGet, "/api/guilds/"+g.ID, nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	guild := asMap(t, body)["guild"].(map[string]any)
	guild["prefix"] = prefix
	status, body = call(t, http.MethodPatch, "/api/guilds/"+g.ID, guild, g.Cookie)
	must(t, status, body, http.StatusOK)
}

func containsRole(roles []string, id string) bool {
	for _, role := range roles {
		if role == id {
			return true
		}
	}
	return false
}

func moderatorCommand(t *testing.T, g *harness.Guild, name, channelID string, options ...*discordgo.ApplicationCommandInteractionDataOption) *discordgo.InteractionCreate {
	t.Helper()
	return commandInteraction(t, g, name, channelID, &discordgo.Member{
		User:        &discordgo.User{ID: harness.UserID, Username: "acorn", GlobalName: harness.UserName},
		Roles:       []string{g.AdminRoleID},
		Permissions: domain.PermAdministrator,
	}, options...)
}

func commandInteraction(t *testing.T, g *harness.Guild, name, channelID string, member *discordgo.Member, options ...*discordgo.ApplicationCommandInteractionDataOption) *discordgo.InteractionCreate {
	t.Helper()
	n := interactionSeq.Add(1)
	return &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
		ID:        fmt.Sprintf("9100000000000%05d", n),
		AppID:     harness.BotUserID,
		Token:     fmt.Sprintf("token-%d", n),
		Type:      discordgo.InteractionApplicationCommand,
		GuildID:   g.ID,
		ChannelID: channelID,
		Member:    member,
		Data: discordgo.ApplicationCommandInteractionData{
			Name:    name,
			Options: options,
		},
	}}
}

func userOption(id string) *discordgo.ApplicationCommandInteractionDataOption {
	return &discordgo.ApplicationCommandInteractionDataOption{
		Name: "user", Type: discordgo.ApplicationCommandOptionUser, Value: id,
	}
}

func stringOption(name, value string) *discordgo.ApplicationCommandInteractionDataOption {
	return &discordgo.ApplicationCommandInteractionDataOption{
		Name: name, Type: discordgo.ApplicationCommandOptionString, Value: value,
	}
}

func intOption(name string, value int) *discordgo.ApplicationCommandInteractionDataOption {
	return &discordgo.ApplicationCommandInteractionDataOption{
		Name: name, Type: discordgo.ApplicationCommandOptionInteger, Value: float64(value),
	}
}

func componentInteraction(t *testing.T, g *harness.Guild, customID, channelID string, member *discordgo.Member) *discordgo.InteractionCreate {
	t.Helper()
	n := interactionSeq.Add(1)
	return &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
		ID:        fmt.Sprintf("9100000000000%05d", n),
		AppID:     harness.BotUserID,
		Token:     fmt.Sprintf("token-%d", n),
		Type:      discordgo.InteractionMessageComponent,
		GuildID:   g.ID,
		ChannelID: channelID,
		Member:    member,
		Data: discordgo.MessageComponentInteractionData{
			CustomID:      customID,
			ComponentType: discordgo.ButtonComponent,
		},
	}}
}

func labelModalEvent(t *testing.T, g *harness.Guild, customID, channelID string, member *discordgo.Member, fields map[string]string) (string, *discordgo.Event) {
	t.Helper()
	n := interactionSeq.Add(1)
	id := fmt.Sprintf("9100000000000%05d", n)
	components := make([]map[string]any, 0, len(fields))
	for key, value := range fields {
		components = append(components, map[string]any{
			"type": 18,
			"component": map[string]any{
				"type": 4, "custom_id": key, "value": value,
			},
		})
	}
	raw, err := json.Marshal(map[string]any{
		"id": id, "application_id": harness.BotUserID, "type": 5,
		"guild_id": g.ID, "channel_id": channelID,
		"token": fmt.Sprintf("token-%d", n), "member": member,
		"data": map[string]any{"custom_id": customID, "components": components},
	})
	if err != nil {
		t.Fatal(err)
	}
	return id, &discordgo.Event{Type: "INTERACTION_CREATE", RawData: raw}
}

func newestPanel(t *testing.T, channelID string) discordmock.Message {
	t.Helper()
	for _, message := range stack.Discord.Messages(channelID) {
		if len(message.CustomIDs) > 0 {
			return message
		}
	}
	t.Fatal("panel message was not posted")
	return discordmock.Message{}
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func assertReply(t *testing.T, interactionID, want string) {
	t.Helper()
	got, ok := stack.Discord.InteractionContent(interactionID)
	if !ok || got != want {
		t.Fatalf("reply %q, want %q", got, want)
	}
}

// findRow returns the item in the JSON list named list whose channelId is
// channelID, failing the test when there is none.
func findRow(t *testing.T, body []byte, list, channelID string) map[string]any {
	t.Helper()
	items, _ := asMap(t, body)[list].([]any)
	for _, item := range items {
		row := item.(map[string]any)
		if row["channelId"] == channelID {
			return row
		}
	}
	t.Fatalf("%s row for channel %s missing from %s", list, channelID, body)
	return nil
}

//go:build e2e

package e2e_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/e2e/harness"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/automodai"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/discordmock"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/bwmarrin/discordgo"
)

var interactionSeq atomic.Int64

func TestBotCommandsUseTheDiscordMock(t *testing.T) {
	t.Run("unknown command", func(t *testing.T) {
		interaction := moderatorCommand(t, "dance", harness.GeneralChannelID)
		stack.Bot.HandleInteraction(interaction)
		assertReply(t, interaction.ID, "I don't know that command.")
	})

	t.Run("missing permission", func(t *testing.T) {
		interaction := commandInteraction(t, "kick", harness.GeneralChannelID, &discordgo.Member{
			User:  &discordgo.User{ID: harness.GuestUserID, Username: "guest"},
			Roles: []string{harness.MemberRoleID},
		})
		stack.Bot.HandleInteraction(interaction)
		assertReply(t, interaction.ID, "You don't have permission to do that.")
	})

	t.Run("kick", func(t *testing.T) {
		const userID = "444444444444444451"
		stack.Discord.AddMember(harness.GuildID, discordmock.Member{
			ID: userID, Username: "pebble", GlobalName: "Pebble", Nick: "Pebble",
			Roles: []string{harness.MemberRoleID},
		})
		interaction := moderatorCommand(t, "kick", harness.GeneralChannelID,
			userOption(userID),
			stringOption("reason", "Broke the canopy rules"),
		)
		stack.Bot.HandleInteraction(interaction)
		reply, ok := stack.Discord.InteractionContent(interaction.ID)
		if !ok || !strings.Contains(reply, "kick") || !strings.Contains(reply, "Broke the canopy rules") {
			t.Fatalf("reply %q", reply)
		}
		if _, still := stack.Discord.Member(harness.GuildID, userID); still {
			t.Fatal("kick left the member in the guild")
		}
		status, body := call(t, http.MethodGet, "/api/guilds/"+harness.GuildID+"/cases", nil, stack.Cookie)
		must(t, status, body, http.StatusOK)
		if !strings.Contains(string(body), "kick") || !strings.Contains(string(body), "Broke the canopy rules") || !strings.Contains(string(body), "Pebble") {
			t.Fatalf("cases %s", body)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		const userID = "444444444444444452"
		stack.Discord.AddMember(harness.GuildID, discordmock.Member{
			ID: userID, Username: "chip", GlobalName: "Chip", Nick: "Chip",
			Roles: []string{harness.MemberRoleID},
		})
		interaction := moderatorCommand(t, "timeout", harness.GeneralChannelID,
			userOption(userID),
			stringOption("reason", "Cooling off"),
			stringOption("duration", "10m"),
		)
		stack.Bot.HandleInteraction(interaction)
		reply, ok := stack.Discord.InteractionContent(interaction.ID)
		if !ok || !strings.Contains(reply, "timeout") || !strings.Contains(reply, "Cooling off") {
			t.Fatalf("reply %q", reply)
		}
		member, still := stack.Discord.Member(harness.GuildID, userID)
		if !still || member.Timeout == nil || !member.Timeout.After(time.Now().Add(5*time.Minute)) {
			t.Fatalf("timeout %#v", member)
		}
	})

	t.Run("slowmode", func(t *testing.T) {
		channelID := "777777777777777781"
		stack.Discord.AddChannel(harness.GuildID, channelID, "slow", int(discordgo.ChannelTypeGuildText))
		interaction := moderatorCommand(t, "slowmode", channelID, intOption("seconds", 20))
		stack.Bot.HandleInteraction(interaction)
		assertReply(t, interaction.ID, "Slowmode is 20 seconds in this channel.")
		channel, ok := stack.Discord.Channel(channelID)
		if !ok || channel.RateLimitPerUser != 20 {
			t.Fatalf("channel %#v", channel)
		}
	})

	t.Run("purge", func(t *testing.T) {
		channelID := "777777777777777782"
		stack.Discord.AddChannel(harness.GuildID, channelID, "sweep", int(discordgo.ChannelTypeGuildText))
		first := stack.Discord.AddMessage(channelID, harness.TargetUserID, "one")
		second := stack.Discord.AddMessage(channelID, harness.TargetUserID, "two")
		third := stack.Discord.AddMessage(channelID, harness.TargetUserID, "three")
		interaction := moderatorCommand(t, "purge", channelID, intOption("count", 3))
		stack.Bot.HandleInteraction(interaction)
		assertReply(t, interaction.ID, "Deleted 3 messages.")
		left := map[string]bool{}
		for _, message := range stack.Discord.Messages(channelID) {
			left[message.ID] = true
		}
		if left[first] || left[second] || left[third] {
			t.Fatalf("purge left messages %#v", left)
		}
	})
}

func TestBotMessagesUseTheDiscordMock(t *testing.T) {
	t.Run("automod deletes an invite", func(t *testing.T) {
		status, body := call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/automod", map[string]any{
			"enabled": true, "blockInvites": true, "blockSpam": false,
			"mentionLimit": 5, "capsPercent": 70, "capsMinLength": 12,
			"badWords": []string{}, "action": "delete", "timeoutSeconds": 60,
			"ignoredChannelIds": []string{}, "ignoredRoleIds": []string{},
		}, stack.Cookie)
		must(t, status, body, http.StatusOK)

		messageID := stack.Discord.AddMessage(harness.GeneralChannelID, "444444444444444453", "come to discord.gg/acorns")
		stack.Bot.HandleMessage(&discordgo.MessageCreate{Message: &discordgo.Message{
			ID: messageID, GuildID: harness.GuildID, ChannelID: harness.GeneralChannelID,
			Content: "come to discord.gg/acorns",
			Author:  &discordgo.User{ID: "444444444444444453", Username: "pebble"},
			Member:  &discordgo.Member{Roles: []string{harness.MemberRoleID}},
		}})
		for _, message := range stack.Discord.Messages(harness.GeneralChannelID) {
			if message.ID == messageID {
				t.Fatal("automod left the invite in the channel")
			}
		}
	})

	t.Run("custom command replies", func(t *testing.T) {
		setPrefix(t, "!")
		status, body := call(t, http.MethodPost, "/api/guilds/"+harness.GuildID+"/commands", map[string]any{
			"name": "wave", "response": `reply("nuts")`, "roleIds": []string{},
		}, stack.Cookie)
		must(t, status, body, http.StatusCreated)

		stack.Bot.HandleMessage(&discordgo.MessageCreate{Message: &discordgo.Message{
			ID: "910000000000009999", GuildID: harness.GuildID, ChannelID: harness.GeneralChannelID,
			Content: "!wave",
			Author:  &discordgo.User{ID: harness.TargetUserID, Username: harness.TargetUsername},
			Member:  &discordgo.Member{Roles: []string{harness.MemberRoleID}},
		}})
		for _, message := range stack.Discord.Messages(harness.GeneralChannelID) {
			if message.Content == "nuts" {
				return
			}
		}
		t.Fatal("custom command did not reply")
	})
}

func TestAutomodAI(t *testing.T) {
	var mode atomic.Value
	mode.Store("unsafe")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer test-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		switch mode.Load() {
		case "down":
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		case "safe":
			fmt.Fprint(w, `{"choices":[{"message":{"content":"Safety: Safe\nCategories: None"}}]}`)
		case "controversial":
			fmt.Fprint(w, `{"choices":[{"message":{"content":"Safety: Controversial\nCategories: Politically Sensitive Topics"}}]}`)
		case "political":
			fmt.Fprint(w, `{"choices":[{"message":{"content":"Safety: Unsafe\nCategories: Politically Sensitive Topics"}}]}`)
		case "mixed":
			fmt.Fprint(w, `{"choices":[{"message":{"content":"Safety: Unsafe\nCategories: Violent, Politically Sensitive Topics"}}]}`)
		default:
			fmt.Fprint(w, `{"choices":[{"message":{"content":"Safety: Unsafe\nCategories: Violent"}}]}`)
		}
		if len(body.Messages) != 1 {
			t.Errorf("messages %#v", body.Messages)
		}
	}))
	logID := "777777777777777781"
	t.Cleanup(func() {
		server.Close()
		stack.Bot.SetAutomodAI(nil)
		stack.Discord.RemoveChannel(logID)
		status, body := call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/logging", map[string]any{
			"enabled": true, "channelId": "", "messageDelete": true, "messageEdit": true,
		}, stack.Cookie)
		if status != http.StatusOK {
			t.Errorf("reset logging %d %s", status, body)
		}
		status, body = call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/automod", map[string]any{
			"enabled": true, "blockInvites": true, "blockSpam": true, "aiEnabled": false,
			"mentionLimit": 5, "capsPercent": 70, "capsMinLength": 12,
			"badWords": []string{}, "action": "delete", "timeoutSeconds": 600,
			"ignoredChannelIds": []string{}, "ignoredRoleIds": []string{},
		}, stack.Cookie)
		if status != http.StatusOK {
			t.Errorf("reset automod %d %s", status, body)
		}
	})
	stack.Bot.SetAutomodAI(automodai.New(automodai.Settings{
		BaseURL: server.URL + "/v1",
		APIKey:  "test-key",
		Model:   "guard",
	}))

	status, body := call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/automod", map[string]any{
		"enabled": true, "aiEnabled": true, "blockInvites": false, "blockSpam": false,
		"mentionLimit": 0, "capsPercent": 0, "capsMinLength": 0,
		"badWords": []string{}, "action": "delete", "timeoutSeconds": 600,
		"ignoredChannelIds": []string{}, "ignoredRoleIds": []string{},
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if asMap(t, body)["aiEnabled"] != true {
		t.Fatalf("ai automod %s", body)
	}
	stack.Discord.AddChannel(harness.GuildID, logID, "logs", int(discordgo.ChannelTypeGuildText))
	status, body = call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/logging", map[string]any{
		"enabled": true, "channelId": logID, "messageDelete": true, "messageEdit": true,
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)

	removed := postMember(t, "a calm note about the weather")
	waitUntil(t, func() bool {
		if messagePresent(removed) {
			return false
		}
		for _, message := range stack.Discord.Messages(logID) {
			if strings.Contains(message.Content, "Automod · ai") && strings.Contains(message.Content, "a calm note about the weather") {
				return true
			}
		}
		return false
	})
	status, body = call(t, http.MethodGet, "/api/guilds/"+harness.GuildID+"/cases", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	var recorded struct {
		Cases []struct {
			Action string `json:"action"`
			Reason string `json:"reason"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(body, &recorded); err != nil {
		t.Fatal(err)
	}
	foundCase := false
	for _, item := range recorded.Cases {
		if item.Action == "automod_delete" && strings.Contains(item.Reason, "flagged by AI moderation (Violent)") {
			foundCase = true
		}
	}
	if !foundCase {
		t.Fatalf("automod case missing: %s", body)
	}

	status, body = call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/automod", map[string]any{
		"enabled": true, "aiEnabled": true, "blockInvites": false, "blockSpam": false,
		"mentionLimit": 0, "capsPercent": 0, "capsMinLength": 0,
		"badWords": []string{}, "action": "delete", "timeoutSeconds": 600,
		"ignoredChannelIds": []string{}, "ignoredRoleIds": []string{},
		"ignoredAiCategories": []string{"Politically Sensitive Topics"},
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)

	mode.Store("political")
	before := calls.Load()
	skipped := postMember(t, "a note in an ignored category")
	waitUntil(t, func() bool { return calls.Load() > before })
	if !messagePresent(skipped) {
		t.Fatal("an ignored category should leave the message up")
	}

	mode.Store("mixed")
	mixed := postMember(t, "a note with a category that is not ignored")
	waitUntil(t, func() bool { return !messagePresent(mixed) })

	mode.Store("safe")
	before = calls.Load()
	kept := postMember(t, "another calm note")
	waitUntil(t, func() bool { return calls.Load() > before })
	if !messagePresent(kept) {
		t.Fatal("safe verdict deleted the message")
	}

	mode.Store("controversial")
	before = calls.Load()
	debated := postMember(t, "a disputed note")
	waitUntil(t, func() bool { return calls.Load() > before })
	if !messagePresent(debated) {
		t.Fatal("controversial verdict deleted the message")
	}

	mode.Store("down")
	before = calls.Load()
	failed := postMember(t, "a note during an outage")
	waitUntil(t, func() bool { return calls.Load() > before })
	if !messagePresent(failed) {
		t.Fatal("a failed check should leave the message up")
	}

	before = calls.Load()
	staffID := stack.Discord.AddMessage(harness.GeneralChannelID, "444444444444444453", "staff note")
	stack.Bot.HandleMessage(&discordgo.MessageCreate{Message: &discordgo.Message{
		ID: staffID, GuildID: harness.GuildID, ChannelID: harness.GeneralChannelID,
		Content: "staff note",
		Author:  &discordgo.User{ID: "444444444444444453", Username: "pebble"},
		Member:  &discordgo.Member{Roles: []string{harness.MemberRoleID}, Permissions: domain.PermManageMessages},
	}})
	if calls.Load() != before || !messagePresent(staffID) {
		t.Fatal("staff message should skip AI moderation")
	}
}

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

func postMember(t *testing.T, content string) string {
	t.Helper()
	messageID := stack.Discord.AddMessage(harness.GeneralChannelID, "444444444444444453", content)
	stack.Bot.HandleMessage(&discordgo.MessageCreate{Message: &discordgo.Message{
		ID: messageID, GuildID: harness.GuildID, ChannelID: harness.GeneralChannelID,
		Content: content,
		Author:  &discordgo.User{ID: "444444444444444453", Username: "pebble"},
		Member:  &discordgo.Member{Roles: []string{harness.MemberRoleID}},
	}})
	return messageID
}

func messagePresent(id string) bool {
	for _, message := range stack.Discord.Messages(harness.GeneralChannelID) {
		if message.ID == id {
			return true
		}
	}
	return false
}

func TestLeaveMessage(t *testing.T) {
	status, body := call(t, http.MethodGet, "/api/guilds/"+harness.GuildID, nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	guild := asMap(t, body)["guild"].(map[string]any)
	guild["leaveChannelId"] = harness.GeneralChannelID
	guild["leaveMessage"] = "Goodbye {username}"
	status, body = call(t, http.MethodPatch, "/api/guilds/"+harness.GuildID, guild, stack.Cookie)
	must(t, status, body, http.StatusOK)

	const userID = "444444444444444454"
	stack.Bot.HandleMemberRemove(&discordgo.GuildMemberRemove{
		Member: &discordgo.Member{
			GuildID: harness.GuildID,
			User:    &discordgo.User{ID: userID, Username: "hazel"},
		},
	})
	for _, message := range stack.Discord.Messages(harness.GeneralChannelID) {
		if message.Content == "Goodbye hazel" {
			return
		}
	}
	t.Fatal("leave message was not posted")
}

func setPrefix(t *testing.T, prefix string) {
	t.Helper()
	status, body := call(t, http.MethodGet, "/api/guilds/"+harness.GuildID, nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	guild := asMap(t, body)["guild"].(map[string]any)
	guild["prefix"] = prefix
	status, body = call(t, http.MethodPatch, "/api/guilds/"+harness.GuildID, guild, stack.Cookie)
	must(t, status, body, http.StatusOK)
}

func TestOpenTicketSurvivesMissingPanelChannel(t *testing.T) {
	status, body := call(t, http.MethodPost, "/api/guilds/"+harness.GuildID+"/channels", map[string]any{
		"name": "Panel move", "purpose": "ticket-category",
	}, stack.Cookie)
	must(t, status, body, http.StatusCreated)
	categoryID, _ := asMap(t, body)["id"].(string)
	status, body = call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/tickets", map[string]any{
		"panelChannelId": "",
		"panelTitle":     "Help",
		"panelBody":      "Tell us what you need.",
		"channels": []any{map[string]any{
			"id": 0, "name": "Help", "purpose": "Tell us what you need.", "enabled": true,
			"categoryId": categoryID, "supportRoleId": harness.ModRoleID,
		}},
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)

	member := &discordgo.Member{
		User:        &discordgo.User{ID: "444444444444444461", Username: "birch"},
		Roles:       []string{harness.AdminRoleID},
		Permissions: domain.PermAdministrator,
	}
	click := componentInteraction(t, domain.TicketCustomID("open", 0), harness.AnnounceChannelID, member)
	click.Message = &discordgo.Message{ID: "777777777777777780", ChannelID: harness.AnnounceChannelID}
	stack.Bot.HandleInteraction(click)
	reply, ok := stack.Discord.InteractionContent(click.ID)
	if !ok || reply != "" {
		t.Fatalf("open form %q", reply)
	}
	status, body = call(t, http.MethodGet, "/api/guilds/"+harness.GuildID, nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	tickets := asMap(t, body)["tickets"].(map[string]any)
	if tickets["panelChannelId"] != harness.AnnounceChannelID {
		t.Fatalf("panel channel %v", tickets["panelChannelId"])
	}

	moved := componentInteraction(t, domain.TicketCustomID("open", 0), harness.GeneralChannelID, member)
	moved.Message = &discordgo.Message{ID: "777777777777777781", ChannelID: harness.GeneralChannelID}
	stack.Bot.HandleInteraction(moved)
	reply, ok = stack.Discord.InteractionContent(moved.ID)
	if !ok || reply != "" {
		t.Fatalf("moved form %q", reply)
	}
	status, body = call(t, http.MethodGet, "/api/guilds/"+harness.GuildID, nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	tickets = asMap(t, body)["tickets"].(map[string]any)
	if tickets["panelChannelId"] != harness.GeneralChannelID {
		t.Fatalf("moved panel channel %v", tickets["panelChannelId"])
	}
}

func TestDeleteButtonRemovesClosedTicketChannel(t *testing.T) {
	status, body := call(t, http.MethodPost, "/api/guilds/"+harness.GuildID+"/channels", map[string]any{
		"name": "Delete test", "purpose": "ticket-category",
	}, stack.Cookie)
	must(t, status, body, http.StatusCreated)
	categoryID, _ := asMap(t, body)["id"].(string)
	status, body = call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/tickets", map[string]any{
		"panelChannelId": harness.GeneralChannelID,
		"panelTitle":     "Help",
		"panelBody":      "Tell us what you need.",
		"channels": []any{map[string]any{
			"id": 0, "name": "Help", "purpose": "Tell us what you need.", "enabled": true,
			"categoryId": categoryID, "supportRoleId": harness.ModRoleID, "logChannelId": harness.AnnounceChannelID,
		}},
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)

	member := &discordgo.Member{
		User:        &discordgo.User{ID: harness.UserID, Username: "acorn", GlobalName: harness.UserName},
		Roles:       []string{harness.AdminRoleID},
		Permissions: domain.PermAdministrator,
	}
	openedID, opened := labelModalEvent(t, domain.TicketCustomID("form", 0), harness.GeneralChannelID, member, map[string]string{
		"subject": "Map pin",
		"details": "The pin is missing.",
	})
	stack.Bot.HandleGatewayEvent(opened)
	reply, ok := stack.Discord.InteractionContent(openedID)
	if !ok || !strings.Contains(reply, "Opened ticket") {
		t.Fatalf("open reply %q", reply)
	}

	status, body = call(t, http.MethodGet, "/api/guilds/"+harness.GuildID+"/tickets", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	openItems, _ := asMap(t, body)["open"].([]any)
	if len(openItems) != 1 {
		t.Fatalf("open tickets %s", body)
	}
	item := openItems[0].(map[string]any)
	ticketID := int64(item["id"].(float64))
	channelID, _ := item["channelId"].(string)
	if channelID == "" {
		t.Fatal("ticket has no channel")
	}
	messages := stack.Discord.Messages(channelID)
	if len(messages) == 0 {
		t.Fatal("ticket channel has no control message")
	}
	claim := componentInteraction(t, domain.TicketCustomID("claim", ticketID), channelID, member)
	claim.Message = &discordgo.Message{ID: messages[0].ID, ChannelID: channelID}
	stack.Bot.HandleInteraction(claim)
	reply, ok = stack.Discord.InteractionContent(claim.ID)
	if !ok || !strings.Contains(reply, "Claimed by <@"+harness.UserID+">") {
		t.Fatalf("claim message %q", reply)
	}
	status, body = call(t, http.MethodGet, "/api/guilds/"+harness.GuildID+"/tickets", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	openItems, _ = asMap(t, body)["open"].([]any)
	if len(openItems) != 1 || openItems[0].(map[string]any)["claimerName"] == "" {
		t.Fatalf("dashboard claim %s", body)
	}

	stack.Bot.HandleInteraction(componentInteraction(t, domain.TicketCustomID("close", ticketID), channelID, member))
	closedID, closed := labelModalEvent(t, domain.TicketCustomID("close-form", ticketID), channelID, member, map[string]string{
		"reason": "Fixed the pin.",
	})
	stack.Bot.HandleGatewayEvent(closed)
	reply, ok = stack.Discord.InteractionContent(closedID)
	if !ok || !strings.Contains(reply, "will be deleted in 10 seconds") {
		t.Fatalf("close reply %q", reply)
	}

	stack.Bot.HandleInteraction(componentInteraction(t, domain.TicketCustomID("delete", ticketID), channelID, member))
	if _, found := stack.Discord.Channel(channelID); found {
		t.Fatal("delete left the ticket channel")
	}
	status, body = call(t, http.MethodGet, "/api/guilds/"+harness.GuildID+"/tickets", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	for _, raw := range asMap(t, body)["closed"].([]any) {
		row := raw.(map[string]any)
		if int64(row["id"].(float64)) == ticketID && row["status"] == "deleted" {
			return
		}
	}
	t.Fatalf("closed tickets %s", body)
}

func TestLevels(t *testing.T) {
	status, body := call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/levels", map[string]any{
		"enabled": true, "xpMin": 20, "xpMax": 20, "rateCount": 1, "rateSeconds": 60,
		"announce": "off", "announceMinLevel": 0, "announceMultiple": 0,
		"ignoredChannelIds": []string{}, "ignoredRoleIds": []string{},
		"rewards": []map[string]any{{"level": 1, "roleId": harness.AdminRoleID}},
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)

	const userID = "444444444444444461"
	stack.Discord.AddMember(harness.GuildID, discordmock.Member{
		ID: userID, Username: "pebble", GlobalName: "Pebble", Nick: "Pebble",
		Roles: []string{harness.MemberRoleID},
	})
	stack.Bot.HandleMessage(&discordgo.MessageCreate{Message: &discordgo.Message{
		ID: "level-msg-1", GuildID: harness.GuildID, ChannelID: harness.GeneralChannelID,
		Content: "hello canopy",
		Author:  &discordgo.User{ID: userID, Username: "pebble", GlobalName: "Pebble"},
		Member:  &discordgo.Member{Nick: "Pebble", Roles: []string{harness.MemberRoleID}},
	}})

	status, body = call(t, http.MethodGet, "/api/guilds/"+harness.GuildID+"/levels", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	board := asMap(t, body)["leaderboard"].([]any)
	if len(board) != 1 {
		t.Fatalf("leaderboard %s", body)
	}
	row := board[0].(map[string]any)
	if row["userId"] != userID || row["xp"] != float64(20) || row["level"] != float64(0) || row["userName"] != "Pebble" {
		t.Fatalf("standing %s", body)
	}

	interaction := levelAdd(t, userID, 80)
	stack.Bot.HandleInteraction(interaction)
	assertReply(t, interaction.ID, "Added 80 XP. Pebble is level 1 with 100 XP.")

	member, ok := stack.Discord.Member(harness.GuildID, userID)
	if !ok || !containsRole(member.Roles, harness.AdminRoleID) {
		t.Fatalf("reward role missing: %+v", member.Roles)
	}

	status, body = call(t, http.MethodGet, "/api/guilds/"+harness.GuildID+"/levels?page=1", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	row = asMap(t, body)["leaderboard"].([]any)[0].(map[string]any)
	if row["xp"] != float64(100) || row["level"] != float64(1) || row["rank"] != float64(1) {
		t.Fatalf("after add %s", body)
	}
	events := asMap(t, body)["events"].([]any)
	if len(events) != 1 || events[0].(map[string]any)["level"] != float64(1) {
		t.Fatalf("events %s", body)
	}
}

func levelAdd(t *testing.T, userID string, amount int) *discordgo.InteractionCreate {
	t.Helper()
	interaction := moderatorCommand(t, "level", harness.GeneralChannelID, &discordgo.ApplicationCommandInteractionDataOption{
		Name: "add", Type: discordgo.ApplicationCommandOptionSubCommand,
		Options: []*discordgo.ApplicationCommandInteractionDataOption{
			userOption(userID),
			intOption("amount", amount),
		},
	})
	data := interaction.ApplicationCommandData()
	data.Resolved = &discordgo.ApplicationCommandInteractionDataResolved{
		Users: map[string]*discordgo.User{
			userID: {ID: userID, Username: "pebble", GlobalName: "Pebble"},
		},
		Members: map[string]*discordgo.Member{
			userID: {Nick: "Pebble", Roles: []string{harness.MemberRoleID}, User: &discordgo.User{ID: userID, GlobalName: "Pebble"}},
		},
	}
	interaction.Data = data
	return interaction
}

func containsRole(roles []string, id string) bool {
	for _, role := range roles {
		if role == id {
			return true
		}
	}
	return false
}

func moderatorCommand(t *testing.T, name, channelID string, options ...*discordgo.ApplicationCommandInteractionDataOption) *discordgo.InteractionCreate {
	t.Helper()
	return commandInteraction(t, name, channelID, &discordgo.Member{
		User:        &discordgo.User{ID: harness.UserID, Username: "acorn", GlobalName: harness.UserName},
		Roles:       []string{harness.AdminRoleID},
		Permissions: domain.PermAdministrator,
	}, options...)
}

func commandInteraction(t *testing.T, name, channelID string, member *discordgo.Member, options ...*discordgo.ApplicationCommandInteractionDataOption) *discordgo.InteractionCreate {
	t.Helper()
	n := interactionSeq.Add(1)
	return &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
		ID:        fmt.Sprintf("9100000000000%05d", n),
		AppID:     harness.BotUserID,
		Token:     fmt.Sprintf("token-%d", n),
		Type:      discordgo.InteractionApplicationCommand,
		GuildID:   harness.GuildID,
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

func componentInteraction(t *testing.T, customID, channelID string, member *discordgo.Member) *discordgo.InteractionCreate {
	t.Helper()
	n := interactionSeq.Add(1)
	return &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
		ID:        fmt.Sprintf("9100000000000%05d", n),
		AppID:     harness.BotUserID,
		Token:     fmt.Sprintf("token-%d", n),
		Type:      discordgo.InteractionMessageComponent,
		GuildID:   harness.GuildID,
		ChannelID: channelID,
		Member:    member,
		Data: discordgo.MessageComponentInteractionData{
			CustomID:      customID,
			ComponentType: discordgo.ButtonComponent,
		},
	}}
}

func labelModalEvent(t *testing.T, customID, channelID string, member *discordgo.Member, fields map[string]string) (string, *discordgo.Event) {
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
		"guild_id": harness.GuildID, "channel_id": channelID,
		"token": fmt.Sprintf("token-%d", n), "member": member,
		"data": map[string]any{"custom_id": customID, "components": components},
	})
	if err != nil {
		t.Fatal(err)
	}
	return id, &discordgo.Event{Type: "INTERACTION_CREATE", RawData: raw}
}

func TestTimedPurgeRuns(t *testing.T) {
	ctx := t.Context()
	guild := "/api/guilds/" + harness.GuildID
	status, body := call(t, http.MethodPut, guild+"/purges/enabled", map[string]any{"enabled": true}, stack.Cookie)
	must(t, status, body, http.StatusOK)

	channelID := "777777777777777796"
	stack.Discord.AddChannel(harness.GuildID, channelID, "lobby", int(discordgo.ChannelTypeGuildText))
	member := stack.Discord.AddMessage(channelID, harness.TargetUserID, "member")
	botMessage := stack.Discord.AddMessageAt(channelID, harness.BotUserID, "bot", time.Now(), true, false)
	pinned := stack.Discord.AddMessageAt(channelID, harness.TargetUserID, "pin", time.Now(), false, true)
	old := stack.Discord.AddMessageAt(channelID, harness.TargetUserID, "old", time.Now().Add(-15*24*time.Hour), false, false)
	status, body = call(t, http.MethodPost, guild+"/purges", map[string]any{"channelId": channelID, "preset": "1h"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if err := stack.MakePurgeDue(ctx, harness.GuildID, channelID); err != nil {
		t.Fatal(err)
	}
	_, casesBefore := call(t, http.MethodGet, guild+"/cases", nil, stack.Cookie)
	stack.Bot.RunDuePurges(ctx)
	left := map[string]bool{}
	for _, message := range stack.Discord.Messages(channelID) {
		left[message.ID] = true
	}
	if left[member] || left[botMessage] || left[pinned] || !left[old] || len(left) != 1 {
		t.Fatalf("messages after wipe %#v", left)
	}
	_, casesAfter := call(t, http.MethodGet, guild+"/cases", nil, stack.Cookie)
	if string(casesBefore) != string(casesAfter) {
		t.Fatalf("purge opened a case\nbefore %s\nafter %s", casesBefore, casesAfter)
	}
	status, body = call(t, http.MethodGet, guild+"/purges", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	row := scheduleRow(t, body, channelID)
	if row["removed"] != float64(3) || row["skipped"] != float64(1) || row["error"] != "" {
		t.Fatalf("result %s", body)
	}

	wideID := "777777777777777797"
	stack.Discord.AddChannel(harness.GuildID, wideID, "wide", int(discordgo.ChannelTypeGuildText))
	for i := 0; i < 150; i++ {
		stack.Discord.AddMessage(wideID, harness.TargetUserID, fmt.Sprintf("m%d", i))
	}
	status, body = call(t, http.MethodPost, guild+"/purges", map[string]any{"channelId": wideID, "preset": "4h"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if err := stack.MakePurgeDue(ctx, harness.GuildID, wideID); err != nil {
		t.Fatal(err)
	}
	stack.Bot.RunDuePurges(ctx)
	if got := len(stack.Discord.Messages(wideID)); got != 0 {
		t.Fatalf("wide channel left %d messages", got)
	}

	blockedID := "777777777777777798"
	stack.Discord.AddChannel(harness.GuildID, blockedID, "blocked", int(discordgo.ChannelTypeGuildText))
	kept := stack.Discord.AddMessage(blockedID, harness.TargetUserID, "stay")
	status, body = call(t, http.MethodPost, guild+"/purges", map[string]any{"channelId": blockedID, "preset": "1h"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	stack.Discord.ForbidChannel(blockedID)
	if err := stack.MakePurgeDue(ctx, harness.GuildID, blockedID); err != nil {
		t.Fatal(err)
	}
	stack.Bot.RunDuePurges(ctx)
	if len(stack.Discord.Messages(blockedID)) != 1 || stack.Discord.Messages(blockedID)[0].ID != kept {
		t.Fatal("forbidden channel lost a message")
	}
	status, body = call(t, http.MethodGet, guild+"/purges", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if scheduleRow(t, body, blockedID)["error"] == "" {
		t.Fatalf("missing failure %s", body)
	}
	stack.Bot.RunDuePurges(ctx)
	if len(stack.Discord.Messages(blockedID)) != 1 {
		t.Fatal("a second run deleted the forbidden channel")
	}

	goneID := "777777777777777799"
	stack.Discord.AddChannel(harness.GuildID, goneID, "gone", int(discordgo.ChannelTypeGuildText))
	status, body = call(t, http.MethodPost, guild+"/purges", map[string]any{"channelId": goneID, "preset": "1h"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	stack.Discord.RemoveChannel(goneID)
	if err := stack.MakePurgeDue(ctx, harness.GuildID, goneID); err != nil {
		t.Fatal(err)
	}
	stack.Bot.RunDuePurges(ctx)
	status, body = call(t, http.MethodGet, guild+"/purges", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if scheduleRow(t, body, goneID)["state"] != "missing" {
		t.Fatalf("missing channel %s", body)
	}
	stack.Bot.RunDuePurges(ctx)
	status, body = call(t, http.MethodGet, guild+"/purges", nil, stack.Cookie)
	if scheduleRow(t, body, goneID)["state"] != "missing" {
		t.Fatalf("missing channel was claimed again %s", body)
	}

	firstID := "777777777777777800"
	secondID := "777777777777777801"
	stack.Discord.AddChannel(harness.GuildID, firstID, "first", int(discordgo.ChannelTypeGuildText))
	stack.Discord.AddChannel(harness.GuildID, secondID, "second", int(discordgo.ChannelTypeGuildText))
	stack.Discord.AddMessage(firstID, harness.TargetUserID, "one")
	secondMessage := stack.Discord.AddMessage(secondID, harness.TargetUserID, "two")
	status, body = call(t, http.MethodPost, guild+"/purges", map[string]any{"channelId": firstID, "preset": "1h"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	status, body = call(t, http.MethodPost, guild+"/purges", map[string]any{"channelId": secondID, "preset": "4h"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if err := stack.MakePurgeDue(ctx, harness.GuildID, firstID); err != nil {
		t.Fatal(err)
	}
	if err := stack.MakePurgeDue(ctx, harness.GuildID, secondID); err != nil {
		t.Fatal(err)
	}
	stack.Bot.RunDuePurges(ctx)
	if len(stack.Discord.Messages(firstID)) != 0 || len(stack.Discord.Messages(secondID)) != 1 {
		t.Fatalf("first %d second %d", len(stack.Discord.Messages(firstID)), len(stack.Discord.Messages(secondID)))
	}
	status, body = call(t, http.MethodDelete, guild+"/purges/"+secondID, nil, stack.Cookie)
	if status != http.StatusNoContent {
		t.Fatalf("remove second %d %s", status, body)
	}
	stack.Bot.RunDuePurges(ctx)
	if got := stack.Discord.Messages(secondID); len(got) != 1 || got[0].ID != secondMessage {
		t.Fatal("removed schedule still wiped")
	}

	status, body = call(t, http.MethodPut, guild+"/purges/enabled", map[string]any{"enabled": false}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	pausedID := "777777777777777802"
	stack.Discord.AddChannel(harness.GuildID, pausedID, "paused", int(discordgo.ChannelTypeGuildText))
	stack.Discord.AddMessage(pausedID, harness.TargetUserID, "pause")
	status, body = call(t, http.MethodPost, guild+"/purges", map[string]any{"channelId": pausedID, "preset": "1h"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if err := stack.MakePurgeDue(ctx, harness.GuildID, pausedID); err != nil {
		t.Fatal(err)
	}
	stack.Bot.RunDuePurges(ctx)
	if len(stack.Discord.Messages(pausedID)) != 1 {
		t.Fatal("a paused schedule wiped a channel")
	}
}

func TestTimedPurgeResumesAfterRestart(t *testing.T) {
	ctx := t.Context()
	guild := "/api/guilds/" + harness.GuildID
	status, body := call(t, http.MethodPut, guild+"/purges/enabled", map[string]any{"enabled": true}, stack.Cookie)
	must(t, status, body, http.StatusOK)

	channelID := "777777777777777803"
	stack.Discord.AddChannel(harness.GuildID, channelID, "resume", int(discordgo.ChannelTypeGuildText))
	stack.Discord.AddMessage(channelID, harness.TargetUserID, "older")
	stack.Discord.AddMessage(channelID, harness.TargetUserID, "old")
	cursor := stack.Discord.AddMessage(channelID, harness.TargetUserID, "posted after the wipe started")
	status, body = call(t, http.MethodPost, guild+"/purges", map[string]any{"channelId": channelID, "preset": "1h"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if err := stack.InterruptPurge(ctx, harness.GuildID, channelID, cursor, 5); err != nil {
		t.Fatal(err)
	}
	if err := stack.Restart(ctx); err != nil {
		t.Fatal(err)
	}
	stack.Bot.RunDuePurges(ctx)

	left := stack.Discord.Messages(channelID)
	if len(left) != 1 || left[0].ID != cursor {
		t.Fatalf("resume should only wipe messages older than the cursor, left %#v", left)
	}
	status, body = call(t, http.MethodGet, guild+"/purges", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	row := scheduleRow(t, body, channelID)
	if row["state"] != "scheduled" || row["removed"] != float64(7) {
		t.Fatalf("resumed wipe %s", body)
	}
}

func TestMessageLifetimeRuns(t *testing.T) {
	ctx := t.Context()
	guild := "/api/guilds/" + harness.GuildID
	status, body := call(t, http.MethodPut, guild+"/purges/enabled", map[string]any{"enabled": true}, stack.Cookie)
	must(t, status, body, http.StatusOK)

	channelID := "777777777777777804"
	stack.Discord.AddChannel(harness.GuildID, channelID, "fleeting", int(discordgo.ChannelTypeGuildText))
	ancient := stack.Discord.AddMessageAt(channelID, harness.TargetUserID, "ancient", time.Now().Add(-15*24*time.Hour), false, false)
	expired := stack.Discord.AddMessageAt(channelID, harness.TargetUserID, "expired", time.Now().Add(-2*time.Hour), false, false)
	almost := stack.Discord.AddMessageAt(channelID, harness.UserID, "almost", time.Now().Add(-50*time.Minute), false, false)
	fresh := stack.Discord.AddMessage(channelID, harness.UserID, "fresh")
	status, body = call(t, http.MethodPost, guild+"/purges/lifetimes", map[string]any{"channelId": channelID, "preset": "1h"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	stack.Bot.RunDueExpiries(ctx)
	left := map[string]bool{}
	for _, message := range stack.Discord.Messages(channelID) {
		left[message.ID] = true
	}
	if left[expired] || !left[almost] || !left[fresh] || !left[ancient] || len(left) != 3 {
		t.Fatalf("messages after the first sweep %#v", left)
	}

	stack.Bot.RunDueExpiries(ctx)
	if len(stack.Discord.Messages(channelID)) != 3 {
		t.Fatal("a sweep ran before it was due")
	}
	late := stack.Discord.AddMessageAt(channelID, harness.TargetUserID, "late", time.Now().Add(-61*time.Minute), false, false)
	if err := stack.MakeExpiryDue(ctx, harness.GuildID, channelID); err != nil {
		t.Fatal(err)
	}
	stack.Bot.RunDueExpiries(ctx)
	for _, message := range stack.Discord.Messages(channelID) {
		if message.ID == late {
			t.Fatal("a message past its lifetime stayed")
		}
	}
	status, body = call(t, http.MethodGet, guild+"/purges", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	row := lifetimeRow(t, body, channelID)
	if row["state"] != "active" || row["removed"] != float64(2) || row["error"] != "" || row["lastSweepAt"] == nil {
		t.Fatalf("lifetime after sweeps %s", body)
	}

	wideID := "777777777777777805"
	stack.Discord.AddChannel(harness.GuildID, wideID, "busy", int(discordgo.ChannelTypeGuildText))
	for i := 0; i < 150; i++ {
		stack.Discord.AddMessageAt(wideID, harness.TargetUserID, fmt.Sprintf("m%d", i), time.Now().Add(-20*time.Minute), false, false)
	}
	keep := stack.Discord.AddMessage(wideID, harness.TargetUserID, "keep")
	status, body = call(t, http.MethodPost, guild+"/purges/lifetimes", map[string]any{"channelId": wideID, "preset": "15m"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	stack.Bot.RunDueExpiries(ctx)
	if got := stack.Discord.Messages(wideID); len(got) != 1 || got[0].ID != keep {
		t.Fatalf("busy channel left %d messages", len(got))
	}

	goneID := "777777777777777806"
	stack.Discord.AddChannel(harness.GuildID, goneID, "vanished", int(discordgo.ChannelTypeGuildText))
	status, body = call(t, http.MethodPost, guild+"/purges/lifetimes", map[string]any{"channelId": goneID, "preset": "1h"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	stack.Discord.RemoveChannel(goneID)
	stack.Bot.RunDueExpiries(ctx)
	status, body = call(t, http.MethodGet, guild+"/purges", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if lifetimeRow(t, body, goneID)["state"] != "missing" {
		t.Fatalf("missing channel %s", body)
	}

	status, body = call(t, http.MethodPut, guild+"/purges/enabled", map[string]any{"enabled": false}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	pausedID := "777777777777777807"
	stack.Discord.AddChannel(harness.GuildID, pausedID, "resting", int(discordgo.ChannelTypeGuildText))
	stack.Discord.AddMessageAt(pausedID, harness.TargetUserID, "old enough", time.Now().Add(-2*time.Hour), false, false)
	status, body = call(t, http.MethodPost, guild+"/purges/lifetimes", map[string]any{"channelId": pausedID, "preset": "1h"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if asMap(t, body)["state"] != "paused" {
		t.Fatalf("paused lifetime %s", body)
	}
	stack.Bot.RunDueExpiries(ctx)
	if len(stack.Discord.Messages(pausedID)) != 1 {
		t.Fatal("a paused message lifetime deleted a message")
	}
}

func TestSelfDestructRuns(t *testing.T) {
	ctx := t.Context()
	guild := "/api/guilds/" + harness.GuildID
	status, body := call(t, http.MethodPut, guild+"/purges/enabled", map[string]any{"enabled": true}, stack.Cookie)
	must(t, status, body, http.StatusOK)

	channelID := "777777777777777810"
	stack.Discord.AddChannel(harness.GuildID, channelID, "ephemeral", int(discordgo.ChannelTypeGuildText))
	earlier := stack.Discord.AddMessageAt(channelID, harness.TargetUserID, "earlier", time.Now().Add(-3*time.Hour), false, false)
	ancient := stack.Discord.AddMessageAt(channelID, harness.TargetUserID, "ancient", time.Now().Add(-15*24*time.Hour), false, false)
	status, body = call(t, http.MethodPost, guild+"/purges/self-destruct", map[string]any{"channelId": channelID, "preset": "1h"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	saved := asMap(t, body)
	if saved["state"] != "active" || saved["backlogAt"] == nil {
		t.Fatalf("saved self-destruct %s", body)
	}

	post := func(authorID string, bot bool, content string) string {
		id := stack.Discord.AddMessage(channelID, authorID, content)
		stack.Bot.HandleMessage(&discordgo.MessageCreate{Message: &discordgo.Message{
			ID: id, ChannelID: channelID, GuildID: harness.GuildID, Content: content, Timestamp: time.Now(),
			Author: &discordgo.User{ID: authorID, Bot: bot},
		}})
		return id
	}
	member := post(harness.TargetUserID, false, "hello")
	botPost := post(harness.BotUserID, true, "beep")
	stack.Bot.RunSelfDestructs(ctx)
	if len(stack.Discord.Messages(channelID)) != 4 {
		t.Fatal("a post self-destructed before its timer ran out")
	}
	status, body = call(t, http.MethodGet, guild+"/purges", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if row := selfDestructRow(t, body, channelID); row["waiting"] != float64(2) {
		t.Fatalf("waiting posts %s", body)
	}

	if err := stack.MakeSelfDestructsDue(ctx, channelID); err != nil {
		t.Fatal(err)
	}
	stack.Bot.RunSelfDestructs(ctx)
	left := map[string]bool{}
	for _, message := range stack.Discord.Messages(channelID) {
		left[message.ID] = true
	}
	if left[member] || left[botPost] || !left[earlier] || !left[ancient] || len(left) != 2 {
		t.Fatalf("after post timers %#v", left)
	}

	if err := stack.MakeBacklogDue(ctx, harness.GuildID, channelID); err != nil {
		t.Fatal(err)
	}
	stack.Bot.RunSelfDestructs(ctx)
	if got := stack.Discord.Messages(channelID); len(got) != 1 || got[0].ID != ancient {
		t.Fatalf("after the backlog %#v", got)
	}
	status, body = call(t, http.MethodGet, guild+"/purges", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	row := selfDestructRow(t, body, channelID)
	if row["waiting"] != float64(0) || row["removed"] != float64(3) || row["backlogAt"] != nil || row["error"] != "" {
		t.Fatalf("after the backlog %s", body)
	}

	stack.Bot.HandleMessage(&discordgo.MessageCreate{Message: &discordgo.Message{
		ID: "1300000000000000001", ChannelID: channelID, GuildID: harness.GuildID, Timestamp: time.Now(),
		Author: &discordgo.User{ID: harness.TargetUserID},
	}})
	if err := stack.MakeSelfDestructsDue(ctx, channelID); err != nil {
		t.Fatal(err)
	}
	stack.Bot.RunSelfDestructs(ctx)
	status, body = call(t, http.MethodGet, guild+"/purges", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if row := selfDestructRow(t, body, channelID); row["waiting"] != float64(0) || row["error"] != "" {
		t.Fatalf("an already-deleted post kept its timer %s", body)
	}

	status, body = call(t, http.MethodPost, guild+"/purges/self-destruct", map[string]any{"channelId": channelID, "preset": "24h"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if asMap(t, body)["backlogAt"] != nil {
		t.Fatalf("a second save armed the backlog again %s", body)
	}

	goneID := "777777777777777811"
	stack.Discord.AddChannel(harness.GuildID, goneID, "poof", int(discordgo.ChannelTypeGuildText))
	status, body = call(t, http.MethodPost, guild+"/purges/self-destruct", map[string]any{"channelId": goneID, "preset": "1h"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	stack.Discord.RemoveChannel(goneID)
	if err := stack.MakeBacklogDue(ctx, harness.GuildID, goneID); err != nil {
		t.Fatal(err)
	}
	stack.Bot.RunSelfDestructs(ctx)
	status, body = call(t, http.MethodGet, guild+"/purges", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if selfDestructRow(t, body, goneID)["state"] != "missing" {
		t.Fatalf("missing channel %s", body)
	}

	status, body = call(t, http.MethodPut, guild+"/purges/enabled", map[string]any{"enabled": false}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	post(harness.TargetUserID, false, "while paused")
	status, body = call(t, http.MethodGet, guild+"/purges", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	row = selfDestructRow(t, body, channelID)
	if row["state"] != "paused" || row["waiting"] != float64(0) {
		t.Fatalf("a paused channel armed a post %s", body)
	}
}

func selfDestructRow(t *testing.T, body []byte, channelID string) map[string]any {
	t.Helper()
	for _, item := range asMap(t, body)["selfDestructs"].([]any) {
		row := item.(map[string]any)
		if row["channelId"] == channelID {
			return row
		}
	}
	t.Fatalf("self-destruct %s missing from %s", channelID, body)
	return nil
}

func TestTicketLanes(t *testing.T) {
	status, body := call(t, http.MethodGet, "/api/guilds/"+harness.GuildID, nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	guild := asMap(t, body)["guild"].(map[string]any)
	guild["modRoleId"] = harness.ModRoleID
	guild["adminRoleId"] = harness.AdminRoleID
	status, body = call(t, http.MethodPatch, "/api/guilds/"+harness.GuildID, guild, stack.Cookie)
	must(t, status, body, http.StatusOK)

	billingCategory := makeCategory(t, "Lane billing")
	accountCategory := makeCategory(t, "Lane account")
	fullCategory := makeCategory(t, "Lane full")
	otherRole := "888888888888888885"
	stack.Discord.AddRole(harness.GuildID, otherRole, "Other support", 12, false)
	for n := 0; n < 50; n++ {
		stack.Discord.AddChildChannel(harness.GuildID, fullCategory, fmt.Sprintf("full-%d", n))
	}

	status, body = call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/tickets", map[string]any{
		"enabled": true, "panelChannelId": harness.GeneralChannelID, "panelTitle": "Help", "panelBody": "Tell us what you need.",
		"channels": []any{ticketChannel(0, "Help", "Tell us what you need.", billingCategory, harness.MemberRoleID, harness.AnnounceChannelID)},
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	status, body = call(t, http.MethodPost, "/api/guilds/"+harness.GuildID+"/tickets/panel", nil, stack.Cookie)
	if status != http.StatusNoContent {
		t.Fatalf("panel %d %s", status, body)
	}
	panel := newestPanel(t, harness.GeneralChannelID)
	if !containsString(panel.Labels, "Open a ticket") || len(panel.CustomIDs) != 1 || !strings.HasPrefix(panel.CustomIDs[0], "sb:ticket:open:") {
		t.Fatalf("one button %#v", panel)
	}

	status, body = call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/tickets", map[string]any{
		"enabled": true, "panelChannelId": harness.GeneralChannelID, "panelTitle": "Help", "panelBody": "Tell us what you need.",
		"channels": []any{
			ticketChannel(0, "Billing", "Bills and refunds", billingCategory, harness.MemberRoleID, harness.AnnounceChannelID),
			ticketChannel(0, "Account help", "Login and access", accountCategory, otherRole, ""),
			ticketChannel(0, "Overflow", "This category is full", fullCategory, harness.MemberRoleID, ""),
		},
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	saved := asMap(t, body)["channels"].([]any)
	billingID := int64(saved[0].(map[string]any)["id"].(float64))
	accountID := int64(saved[1].(map[string]any)["id"].(float64))
	fullID := int64(saved[2].(map[string]any)["id"].(float64))
	status, body = call(t, http.MethodPost, "/api/guilds/"+harness.GuildID+"/tickets/panel", nil, stack.Cookie)
	if status != http.StatusNoContent {
		t.Fatalf("panel %d %s", status, body)
	}
	panel = newestPanel(t, harness.GeneralChannelID)
	if !containsString(panel.Labels, "Billing") || !containsString(panel.Labels, "Account help") || containsString(panel.Labels, "Open a ticket") {
		t.Fatalf("named buttons %#v", panel)
	}
	if !strings.Contains(panel.Content, "Bills and refunds") || !strings.Contains(panel.Content, "Login and access") {
		t.Fatalf("panel text %q", panel.Content)
	}

	member := &discordgo.Member{User: &discordgo.User{ID: "444444444444444471", Username: "maple"}, Roles: []string{harness.MemberRoleID}}
	legacy := componentInteraction(t, domain.TicketCustomID("open", 0), harness.GeneralChannelID, member)
	stack.Bot.HandleInteraction(legacy)
	reply, ok := stack.Discord.InteractionContent(legacy.ID)
	if !ok || reply != "Choose a ticket channel." {
		t.Fatalf("legacy button %q", reply)
	}
	if !containsString(stack.Discord.InteractionCustomIDs(legacy.ID), domain.TicketCustomID("pick", 0)) {
		t.Fatalf("lane select %v", stack.Discord.InteractionCustomIDs(legacy.ID))
	}

	openLane(t, member, billingID, "Bill question", "The charge is wrong.")
	openLane(t, member, accountID, "Login", "I cannot sign in.")
	again := submitLane(t, member, billingID, "Another bill", "Still wrong.")
	reply, ok = stack.Discord.InteractionContent(again)
	if !ok || !strings.Contains(reply, "You already have ticket") || !strings.Contains(reply, "open") {
		t.Fatalf("second open %q", reply)
	}

	status, body = call(t, http.MethodGet, "/api/guilds/"+harness.GuildID+"/tickets", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	openItems := asMap(t, body)["open"].([]any)
	var billingTicket map[string]any
	for _, item := range openItems {
		row := item.(map[string]any)
		if int64(row["id"].(float64)) > 0 && row["channelName"] == "Billing" {
			billingTicket = row
		}
		if row["channelName"] == "" || row["channelPurpose"] == "" {
			t.Fatalf("unnamed open ticket %s", body)
		}
	}
	if billingTicket == nil {
		t.Fatalf("billing ticket %s", body)
	}
	channelID, _ := billingTicket["channelId"].(string)
	channel, found := stack.Discord.Channel(channelID)
	if !found || channel.ParentID != billingCategory {
		t.Fatalf("parent %v %v", found, channel.ParentID)
	}
	view := int64(discordgo.PermissionViewChannel)
	manage := int64(discordgo.PermissionManageChannels)
	if !stack.Discord.Allows(channelID, harness.MemberRoleID, view) || !stack.Discord.Allows(channelID, harness.ModRoleID, view) || !stack.Discord.Allows(channelID, harness.AdminRoleID, view) {
		t.Fatal("support, mod, or admin cannot view the billing ticket")
	}
	if !stack.Discord.Denies(channelID, harness.GuildID, view) {
		t.Fatal("everyone can view the billing ticket")
	}
	if stack.Discord.Allows(channelID, otherRole, view) || stack.Discord.Allows(channelID, harness.ModRoleID, manage) {
		t.Fatal("the other support role can view billing, or a staff role can manage the channel")
	}

	other := &discordgo.Member{User: &discordgo.User{ID: "444444444444444472", Username: "cedar"}, Roles: []string{otherRole}}
	ticketID := int64(billingTicket["id"].(float64))
	claim := componentInteraction(t, domain.TicketCustomID("claim", ticketID), channelID, other)
	claim.Message = &discordgo.Message{ID: "777777777777777790", ChannelID: channelID}
	stack.Bot.HandleInteraction(claim)
	reply, ok = stack.Discord.InteractionContent(claim.ID)
	if !ok || reply != "You don't have permission to do that." {
		t.Fatalf("other role claim %q", reply)
	}
	mod := &discordgo.Member{User: &discordgo.User{ID: "444444444444444473", Username: "spruce"}, Roles: []string{harness.ModRoleID}}
	claim = componentInteraction(t, domain.TicketCustomID("claim", ticketID), channelID, mod)
	claim.Message = &discordgo.Message{ID: "777777777777777790", ChannelID: channelID}
	stack.Bot.HandleInteraction(claim)
	reply, ok = stack.Discord.InteractionContent(claim.ID)
	if !ok || !strings.Contains(reply, "Claimed by") {
		t.Fatalf("mod claim %q", reply)
	}

	stack.Bot.HandleInteraction(componentInteraction(t, domain.TicketCustomID("close", ticketID), channelID, mod))
	closedID, closed := labelModalEvent(t, domain.TicketCustomID("close-form", ticketID), channelID, mod, map[string]string{"reason": "Refunded."})
	stack.Bot.HandleGatewayEvent(closed)
	foundTranscript := false
	for _, message := range stack.Discord.Messages(harness.AnnounceChannelID) {
		if strings.Contains(message.Content, "Channel: Billing") && strings.Contains(message.Content, "Purpose: Bills and refunds") {
			foundTranscript = true
		}
	}
	if !foundTranscript {
		t.Fatal("transcript did not name the ticket channel")
	}
	reply, ok = stack.Discord.InteractionContent(closedID)
	if !ok || !strings.Contains(reply, "will be deleted in 10 seconds") {
		t.Fatalf("close %q", reply)
	}
	reopen := componentInteraction(t, domain.TicketCustomID("reopen", ticketID), channelID, mod)
	reopen.Message = &discordgo.Message{ID: "777777777777777791", ChannelID: channelID}
	stack.Bot.HandleInteraction(reopen)
	if !stack.Discord.Allows(channelID, harness.MemberRoleID, view) || !stack.Discord.Allows(channelID, harness.ModRoleID, view) {
		t.Fatal("reopen dropped the staff overwrites")
	}

	fullMember := &discordgo.Member{User: &discordgo.User{ID: "444444444444444474", Username: "pine"}, Roles: []string{harness.MemberRoleID}}
	fullOpen := submitLane(t, fullMember, fullID, "Nowhere", "The category is full.")
	reply, ok = stack.Discord.InteractionContent(fullOpen)
	if !ok || reply != "This category is full. Discord allows 50 channels in a category. Close or delete a ticket, then try again." {
		t.Fatalf("full category %q", reply)
	}

	status, body = call(t, http.MethodPut, "/api/guilds/"+harness.GuildID+"/tickets", map[string]any{
		"enabled": true, "panelChannelId": harness.GeneralChannelID, "panelTitle": "Help", "panelBody": "Tell us what you need.",
		"channels": []any{ticketChannel(billingID, "Billing", "Bills and refunds", billingCategory, harness.MemberRoleID, harness.AnnounceChannelID)},
	}, stack.Cookie)
	must(t, status, body, http.StatusBadRequest)
	if !strings.Contains(string(body), "Close the open tickets on this channel before removing it.") {
		t.Fatalf("remove open lane %s", body)
	}
}

func openLane(t *testing.T, member *discordgo.Member, laneID int64, subject, details string) {
	t.Helper()
	id := submitLane(t, member, laneID, subject, details)
	reply, ok := stack.Discord.InteractionContent(id)
	if !ok || !strings.Contains(reply, "Opened ticket") {
		t.Fatalf("open lane %d %q", laneID, reply)
	}
}

func submitLane(t *testing.T, member *discordgo.Member, laneID int64, subject, details string) string {
	t.Helper()
	id, event := labelModalEvent(t, domain.TicketCustomID("form", laneID), harness.GeneralChannelID, member, map[string]string{
		"subject": subject, "details": details,
	})
	stack.Bot.HandleGatewayEvent(event)
	return id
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

func scheduleRow(t *testing.T, body []byte, channelID string) map[string]any {
	t.Helper()
	for _, item := range asMap(t, body)["schedules"].([]any) {
		row := item.(map[string]any)
		if row["channelId"] == channelID {
			return row
		}
	}
	t.Fatalf("schedule %s missing from %s", channelID, body)
	return nil
}

func TestReactionRoleSetGates(t *testing.T) {
	base := "/api/guilds/" + harness.GuildID
	status, body := call(t, http.MethodPut, base+"/reaction-roles/enabled", map[string]any{"enabled": true}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	status, body = call(t, http.MethodPost, base+"/roles", map[string]any{"name": "Acorn Club"}, stack.Cookie)
	if status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("role %d %s", status, body)
	}
	clubID := asMap(t, body)["id"].(string)
	status, body = call(t, http.MethodPost, base+"/reaction-roles/sets", map[string]any{
		"channelId": harness.AnnounceChannelID, "body": "Join the club.",
		"allowRoleIds": []string{harness.MemberRoleID}, "blockRoleIds": []string{harness.ModRoleID},
	}, stack.Cookie)
	must(t, status, body, http.StatusCreated)
	set := asMap(t, body)
	setID := fmt.Sprint(int(set["id"].(float64)))
	messageID := set["messageId"].(string)
	status, body = call(t, http.MethodPost, base+"/reaction-roles/sets/"+setID+"/roles", map[string]any{
		"emoji": "🌰", "roleId": clubID,
	}, stack.Cookie)
	must(t, status, body, http.StatusCreated)

	react := func(userID string, added bool, member *discordgo.Member) {
		reaction := &discordgo.MessageReaction{
			UserID: userID, MessageID: messageID, ChannelID: harness.AnnounceChannelID, GuildID: harness.GuildID,
			Emoji: discordgo.Emoji{Name: "🌰"},
		}
		if added {
			stack.Bot.HandleReactionAdd(&discordgo.MessageReactionAdd{MessageReaction: reaction, Member: member})
		} else {
			stack.Bot.HandleReactionRemove(&discordgo.MessageReactionRemove{MessageReaction: reaction})
		}
	}
	hasClub := func(userID string) bool {
		member, ok := stack.Discord.Member(harness.GuildID, userID)
		return ok && domain.ContainsID(member.Roles, clubID)
	}
	removed := func(userID string) bool {
		for _, message := range stack.Discord.Messages(harness.AnnounceChannelID) {
			if message.ID == messageID {
				for _, entry := range message.RemovedReactions {
					if entry == "🌰|"+userID {
						return true
					}
				}
			}
		}
		return false
	}

	react(harness.TargetUserID, true, &discordgo.Member{Roles: []string{harness.MemberRoleID}})
	if !hasClub(harness.TargetUserID) || removed(harness.TargetUserID) {
		t.Fatal("an allowed member should get the role and keep the reaction")
	}
	react(harness.TargetUserID, false, nil)
	if hasClub(harness.TargetUserID) {
		t.Fatal("removing the reaction should drop the role")
	}

	if err := stack.Bot.Session().GuildMemberRoleAdd(harness.GuildID, harness.UserID, clubID); err != nil {
		t.Fatal(err)
	}
	react(harness.UserID, true, nil)
	if !removed(harness.UserID) {
		t.Fatal("a member without an allowed role should have the reaction removed")
	}
	react(harness.UserID, false, nil)
	if !hasClub(harness.UserID) {
		t.Fatal("the bot's own reaction removal should not take away a role the member already had")
	}

	if err := stack.Bot.Session().GuildMemberRoleAdd(harness.GuildID, harness.GuestUserID, harness.ModRoleID); err != nil {
		t.Fatal(err)
	}
	react(harness.GuestUserID, true, nil)
	if hasClub(harness.GuestUserID) || !removed(harness.GuestUserID) {
		t.Fatal("a blocked role should win over an allowed role")
	}
	if err := stack.Bot.Session().GuildMemberRoleRemove(harness.GuildID, harness.GuestUserID, harness.ModRoleID); err != nil {
		t.Fatal(err)
	}
}

func lifetimeRow(t *testing.T, body []byte, channelID string) map[string]any {
	t.Helper()
	for _, item := range asMap(t, body)["lifetimes"].([]any) {
		row := item.(map[string]any)
		if row["channelId"] == channelID {
			return row
		}
	}
	t.Fatalf("message lifetime %s missing from %s", channelID, body)
	return nil
}

func assertReply(t *testing.T, interactionID, want string) {
	t.Helper()
	got, ok := stack.Discord.InteractionContent(interactionID)
	if !ok || got != want {
		t.Fatalf("reply %q, want %q", got, want)
	}
}

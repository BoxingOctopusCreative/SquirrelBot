//go:build e2e

package e2e_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestApplicationMessageFollowsTheKickSetting(t *testing.T) {
	g := newGuild(t)
	guild := "/api/guilds/" + g.ID
	channelID := "777777777777777788"
	stack.Discord.AddChannel(g.ID, channelID, "start-here", int(discordgo.ChannelTypeGuildText))
	save := func(kicks bool, minAge int) {
		t.Helper()
		status, body := call(t, http.MethodPut, guild+"/gate", map[string]any{
			"active": true, "enabled": kicks, "deadlineSeconds": 86400, "warnBeforeSeconds": 3600, "minAge": minAge,
			"kickReason":   "Did not finish the server application in time",
			"logChannelId": g.GeneralChannelID,
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
	}
	panel := func() string {
		t.Helper()
		var found []string
		for _, message := range stack.Discord.Messages(channelID) {
			if slices.Contains(message.CustomIDs, "sb:verify") {
				found = append(found, message.Content)
			}
		}
		if len(found) != 1 {
			t.Fatalf("want one application message, got %q", found)
		}
		return found[0]
	}

	save(false, 21)
	status, body := call(t, http.MethodPost, guild+"/gate/panel", map[string]any{"channelId": channelID}, g.Cookie)
	must(t, status, body, http.StatusNoContent)
	if text := panel(); strings.Contains(text, "removed") || !strings.Contains(text, "21 or older") {
		t.Fatalf("kicks off: %q", text)
	}

	save(true, 21)
	if text := panel(); !strings.Contains(text, "If the time runs out first, you will be removed.") {
		t.Fatalf("kicks on: %q", text)
	}

	save(true, 25)
	if text := panel(); !strings.Contains(text, "25 or older") {
		t.Fatalf("min age: %q", text)
	}

	save(false, 25)
	if text := panel(); strings.Contains(text, "removed") {
		t.Fatalf("kicks off again: %q", text)
	}
}

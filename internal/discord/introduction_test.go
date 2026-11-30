package discord

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/BoxingOctopus/squirrelbot/internal/discordmock"
	"github.com/bwmarrin/discordgo"
)

func TestIntroductionPostKeepsTheIDWhenDiscordgoCannotDecode(t *testing.T) {
	const channelID = "777777777777777771"
	body := []byte(`{
		"id": "999999999999999999",
		"channel_id": "777777777777777771",
		"content": "### New User Intro: <@444444444444444444>",
		"timestamp": "2026-11-29T19:00:00.000000+00:00",
		"edited_timestamp": null,
		"tts": false,
		"mention_everyone": false,
		"mention_roles": [],
		"attachments": [],
		"embeds": [],
		"pinned": false,
		"type": 0,
		"author": {"id": "555555555555555555", "username": "squirrel", "discriminator": "0", "avatar": null, "global_name": null},
		"mentions": [{"id": "444444444444444444", "username": "fern", "discriminator": "0", "avatar": null, "global_name": null}],
		"member": {"roles": [], "joined_at": "2020-01-01T00:00:00.000000+00:00", "deaf": false, "mute": false, "permissions": 2147483648},
		"components": [{"type": 20, "id": 1}]
	}`)
	var decoded discordgo.Message
	if err := json.Unmarshal(body, &decoded); err == nil || decoded.ID != "" {
		t.Fatal("discordgo decoded a message body it is expected to reject")
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	dest, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	session, err := discordgo.New("Bot test-token")
	if err != nil {
		t.Fatal(err)
	}
	session.Client = &http.Client{Transport: discordmock.NewTransport(nil, dest)}

	sent, err := session.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{Content: "bio"})
	if err == nil || (sent != nil && sent.ID != "") {
		t.Fatalf("discordgo returned a message from a body it cannot decode: %v %#v", err, sent)
	}

	posted, err := postChannelMessage(session, channelID, channelMessageBody{
		Content: "### New User Intro: <@444444444444444444>",
		AllowedMentions: &discordgo.MessageAllowedMentions{
			Parse: []discordgo.AllowedMentionType{}, Users: []string{"444444444444444444"},
		},
	})
	if err != nil || posted == nil || posted.ID != "999999999999999999" {
		t.Fatalf("posted %v %#v", err, posted)
	}
}

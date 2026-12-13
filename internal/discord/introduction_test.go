package discord

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/discordmock"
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

func TestIntroClickIsReadWhenDiscordgoCannotDecodeTheMessage(t *testing.T) {
	raw := []byte(`{
		"id": "123456789012345678",
		"application_id": "555555555555555555",
		"type": 3,
		"guild_id": "111111111111111111",
		"channel_id": "777777777777777771",
		"token": "token",
		"app_permissions": 2147483648,
		"member": {
			"user": {"id": "222222222222222222", "username": "acorn", "discriminator": "0"},
			"roles": [],
			"joined_at": "2020-01-01T00:00:00.000000+00:00",
			"deaf": false,
			"mute": false,
			"permissions": 2147483648
		},
		"message": {
			"id": "999999999999999999",
			"channel_id": "777777777777777771",
			"content": "Introduce yourself.",
			"timestamp": "2026-11-29T19:00:00.000000+00:00",
			"type": 0,
			"components": [{"type": 20, "id": 1}]
		},
		"data": {"custom_id": "sb:intro:open", "component_type": 2}
	}`)
	if discordgoParsedComponent(raw) {
		t.Fatal("discordgo decoded a click it is expected to reject")
	}
	interaction, ok := introButtonFromEvent(raw)
	if !ok || interaction.Member == nil || interaction.Member.User.ID != "222222222222222222" {
		t.Fatalf("click %+v ok %v", interaction, ok)
	}
	if interaction.MessageComponentData().CustomID != "sb:intro:open" {
		t.Fatalf("custom id %s", interaction.MessageComponentData().CustomID)
	}
}

func TestIntroMessageMissingIgnoresABodyDiscordgoCannotDecode(t *testing.T) {
	const channelID = "777777777777777771"
	const messageID = "999999999999999999"
	body := []byte(`{
		"id": "999999999999999999",
		"channel_id": "777777777777777771",
		"content": "Introduce yourself.",
		"timestamp": "2026-11-29T19:00:00.000000+00:00",
		"type": 0,
		"member": {"roles": [], "joined_at": "2020-01-01T00:00:00.000000+00:00", "deaf": false, "mute": false, "permissions": 2147483648},
		"components": [{"type": 20, "id": 1}]
	}`)
	var decoded discordgo.Message
	if err := json.Unmarshal(body, &decoded); err == nil {
		t.Fatal("discordgo decoded the button message")
	}
	bot, requests := introHTTPBot(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch {
			payload, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(payload), `"custom_id":"sb:intro:open"`) {
				t.Errorf("patch %s", payload)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	})
	if bot.introMessageMissing(channelID, messageID) {
		t.Fatal("the saved button was treated as missing")
	}
	if err := bot.rewriteIntroButton(bot.session, channelID, messageID); err != nil {
		t.Fatal(err)
	}
	if len(requests()) != 2 || requests()[1] != http.MethodPatch {
		t.Fatalf("requests %v", requests())
	}
}

func TestIntroMessageMissingLeavesTheButtonWhenTheChannelIsNotReady(t *testing.T) {
	bot, _ := introHTTPBot(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Unknown Channel","code":10003}`))
	})
	if bot.introMessageMissing("777777777777777771", "999999999999999999") {
		t.Fatal("a channel that is not ready was treated as a missing button")
	}
	gone, _ := introHTTPBot(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Unknown Message","code":10008}`))
	})
	if !gone.introMessageMissing("777777777777777771", "999999999999999999") {
		t.Fatal("a deleted button was kept")
	}
}

func introHTTPBot(t *testing.T, handler http.HandlerFunc) (*Bot, func() []string) {
	t.Helper()
	var methods []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		handler(w, r)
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
	return &Bot{session: session}, func() []string { return methods }
}

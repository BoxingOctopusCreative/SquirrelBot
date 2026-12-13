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
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

func TestClaimInteractionOnce(t *testing.T) {
	bot := &Bot{seen: newSeenInteractions()}
	if !bot.claimInteraction("123") || bot.claimInteraction("123") {
		t.Fatal("a second delivery of the same interaction was answered again")
	}
	if !bot.claimInteraction("456") {
		t.Fatal("a different interaction was dropped")
	}
}

func TestUnparsedIntroClickIsLeftForTheGateway(t *testing.T) {
	raw := []byte(`{
		"id": "123456789012345678",
		"application_id": "555555555555555555",
		"type": 3,
		"token": "token",
		"app_permissions": 2147483648,
		"data": {"custom_id": "sb:intro:open", "component_type": 2}
	}`)
	var created discordgo.InteractionCreate
	if err := json.Unmarshal(raw, &created); err == nil {
		t.Fatal("discordgo decoded a click with a numeric permission")
	}
	if handlesInteraction(&created) {
		t.Fatal("a click discordgo cannot decode was taken by the typed handler")
	}
	parsed := &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
		ID:   "123456789012345678",
		Type: discordgo.InteractionMessageComponent,
		Data: discordgo.MessageComponentInteractionData{CustomID: domain.IntroCustomID("open", "")},
	}}
	if !handlesInteraction(parsed) {
		t.Fatal("a decoded introduction button was ignored")
	}
}

func TestUnknownChannelIsOnlyAMissingChannel(t *testing.T) {
	gone, _ := httpBot(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"message":"Unknown Channel","code":10003}`)
	})
	if !gone.unknownChannel("1568475560538013708") {
		t.Fatal("a deleted channel was kept")
	}
	hidden, _ := httpBot(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"message":"Missing Access","code":50001}`)
	})
	if hidden.unknownChannel("1568475560538013708") {
		t.Fatal("a hidden channel was treated as deleted")
	}
}

func TestSendLevelUpDirectsTheMemberWhenTheChannelForbidsTheBot(t *testing.T) {
	const channelID = "1577949206235062272"
	const userID = "1316154060277022761"
	var paths []string
	bot, _ := httpBot(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "/users/@me/channels"):
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"id":"900000000000000001","type":1}`)
		case strings.Contains(r.URL.Path, "/channels/"+channelID+"/"):
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"message":"Missing Permissions","code":50013}`)
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"id":"900000000000000002","channel_id":"900000000000000001"}`)
		}
	})
	bot.sendLevelUp(store.LevelSettings{Announce: domain.AnnounceCurrent}, "1263145242148737135", channelID, userID, "ada", 2, 40)
	joined := strings.Join(paths, "\n")
	if !strings.Contains(joined, "/channels/"+channelID+"/messages") {
		t.Fatalf("channel post missing: %s", joined)
	}
	if !strings.Contains(joined, "/users/@me/channels") || !strings.Contains(joined, "/channels/900000000000000001/messages") {
		t.Fatalf("direct message missing: %s", joined)
	}
}

func httpBot(t *testing.T, handler http.HandlerFunc) (*Bot, func() []string) {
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

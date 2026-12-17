package discord

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/discordmock"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/bwmarrin/discordgo"
)

func TestApplicationReviewEmbed(t *testing.T) {
	userID := "1570661307189821511"
	embed := applicationReviewEmbed(userID, "Acorn", []domain.GateAnswer{
		{Question: domain.AgeQuestion, Answer: "30"},
		{Question: "Where did you find us?", Answer: "the dashboard"},
	}, "")
	raw, err := json.Marshal(embed)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, piece := range []string{"Application waiting", "Acorn", userID, domain.AgeQuestion, "30", "Where did you find us?", "the dashboard"} {
		if !strings.Contains(body, piece) {
			t.Fatalf("embed missing %q: %s", piece, body)
		}
	}
	buttons := gateReviewButtons(userID)
	row, ok := buttons[0].(discordgo.ActionsRow)
	if !ok || len(row.Components) != 2 {
		t.Fatal("expected approve and reject")
	}
	approve, ok := row.Components[0].(discordgo.Button)
	if !ok || approve.CustomID != domain.GateReviewCustomID("approve", userID) {
		t.Fatalf("approve id %v", row.Components[0])
	}
}

func TestReviewAnswersReadTheEmbedBack(t *testing.T) {
	answers := []domain.GateAnswer{
		{Question: domain.AgeQuestion, Answer: "30"},
		{Question: "Where did you find us?", Answer: "the dashboard"},
	}
	embed := applicationReviewEmbed("1570661307189821511", "Acorn", answers, "Approved by Fern")
	got := reviewAnswers(&discordgo.Message{Embeds: []*discordgo.MessageEmbed{embed}})
	if len(got) != 2 || got[0] != answers[0] || got[1] != answers[1] {
		t.Fatalf("answers %#v", got)
	}
	if got := reviewAnswers(&discordgo.Message{}); got == nil || len(got) != 0 {
		t.Fatalf("no embed %#v", got)
	}
}

func TestApplyApprovalRoles(t *testing.T) {
	const (
		guildID    = "111111111111111111"
		userID     = "444444444444444444"
		memberRole = "888888888888888881"
		guestRole  = "888888888888888882"
		missing    = "555555555555555555"
	)
	mock := discordmock.New()
	mock.AddGuild(guildID, "Canopy", "666666666666666666")
	mock.AddRole(guildID, memberRole, "Members", 10, false)
	mock.AddRole(guildID, guestRole, "Applicants", 5, false)
	mock.AddMember(guildID, discordmock.Member{ID: userID, Username: "acorn", Roles: []string{guestRole}})
	server := httptest.NewServer(mock)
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
	bot := &Bot{session: session, log: slog.New(slog.DiscardHandler)}

	if err := bot.applyApprovalRoles(guildID, userID, nil, nil); err != nil {
		t.Fatal(err)
	}
	before, ok := mock.Member(guildID, userID)
	if !ok || len(before.Roles) != 1 || before.Roles[0] != guestRole {
		t.Fatalf("empty lists changed roles %#v", before.Roles)
	}
	if err := bot.applyApprovalRoles(guildID, userID, []string{memberRole}, []string{guestRole}); err != nil {
		t.Fatal(err)
	}
	after, ok := mock.Member(guildID, userID)
	if !ok || !domain.ContainsID(after.Roles, memberRole) || domain.ContainsID(after.Roles, guestRole) {
		t.Fatalf("roles %#v", after.Roles)
	}
	if err := bot.applyApprovalRoles(guildID, missing, []string{memberRole}, nil); err == nil || statusOf(err) != http.StatusNotFound {
		t.Fatalf("missing member %v", err)
	}
}

func TestHandlesGateReview(t *testing.T) {
	parsed := &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
		ID:   "1570661307189821512",
		Type: discordgo.InteractionMessageComponent,
		Data: discordgo.MessageComponentInteractionData{
			CustomID: domain.GateReviewCustomID("approve", "1570661307189821511"),
		},
	}}
	if !handlesInteraction(parsed) {
		t.Fatal("approve should be handled")
	}
}

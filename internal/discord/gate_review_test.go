package discord

import (
	"encoding/json"
	"strings"
	"testing"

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

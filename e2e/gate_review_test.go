//go:build e2e

package e2e_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/BoxingOctopusCreative/SquirrelBot/e2e/harness"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/discordmock"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/bwmarrin/discordgo"
)

func TestDashboardReviewsApplications(t *testing.T) {
	guild := "/api/guilds/" + harness.GuildID
	reviewChannel := "777777777777777797"
	stack.Discord.AddChannel(harness.GuildID, reviewChannel, "application-review", int(discordgo.ChannelTypeGuildText))
	status, body := call(t, http.MethodPut, guild+"/gate", map[string]any{
		"active": true, "enabled": false, "deadlineSeconds": 86400, "warnBeforeSeconds": 3600, "minAge": 21,
		"kickReason":      "Did not finish the server application in time",
		"questions":       []string{"Where did you find us?"},
		"assignRoleIds":   []string{harness.MemberRoleID},
		"logChannelId":    harness.GeneralChannelID,
		"reviewChannelId": reviewChannel,
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)

	approveID := "444444444444444481"
	rejectID := "444444444444444482"
	apply(t, approveID, "maple", "30", "a friend\nfrom school")
	apply(t, rejectID, "thorn", "40", "spam bots")
	approvePost := reviewPostID(t, reviewChannel, approveID)
	rejectPost := reviewPostID(t, reviewChannel, rejectID)

	status, body = call(t, http.MethodGet, guild+"/gate/members/"+approveID, nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	var app struct {
		Status    string `json:"status"`
		PostFound bool   `json:"postFound"`
		Answers   []struct {
			Question string `json:"question"`
			Answer   string `json:"answer"`
		} `json:"answers"`
	}
	if err := json.Unmarshal(body, &app); err != nil {
		t.Fatal(err)
	}
	if app.Status != "review" || !app.PostFound || len(app.Answers) != 2 || app.Answers[0].Question != domain.AgeQuestion ||
		app.Answers[0].Answer != "30" || app.Answers[1].Question != "Where did you find us?" || app.Answers[1].Answer != "a friend from school" {
		t.Fatalf("application %s", body)
	}
	if strings.Contains(string(body), reviewChannel) {
		t.Fatalf("application leaks the review post %s", body)
	}
	// The answers come from Discord. A deleted post leaves nothing to show.
	apply(t, "444444444444444483", "birchling", "25", "a poster")
	gonePost := reviewPostID(t, reviewChannel, "444444444444444483")
	deleteMessage(t, reviewChannel, gonePost)
	status, body = call(t, http.MethodGet, guild+"/gate/members/444444444444444483", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if asMap(t, body)["postFound"] != false || asMap(t, body)["answers"] != nil {
		t.Fatalf("deleted post %s", body)
	}
	status, body = call(t, http.MethodPost, guild+"/gate/members/444444444444444483/review", map[string]any{"action": "approve"}, stack.Cookie)
	must(t, status, body, http.StatusOK)

	status, body = call(t, http.MethodPost, guild+"/gate/members/"+approveID+"/review", map[string]any{"action": "maybe"}, stack.Cookie)
	must(t, status, body, http.StatusBadRequest)
	status, body = call(t, http.MethodPost, guild+"/gate/members/"+approveID+"/review", map[string]any{"action": "approve"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if asMap(t, body)["message"] != "Approved. Their roles were updated." {
		t.Fatalf("approve %s", body)
	}
	member, ok := stack.Discord.Member(harness.GuildID, approveID)
	if !ok || !slices.Contains(member.Roles, harness.MemberRoleID) {
		t.Fatalf("approved roles %#v", member.Roles)
	}
	if post := postByID(t, reviewChannel, approvePost); len(post.CustomIDs) != 0 {
		t.Fatalf("approved post kept its buttons %v", post.CustomIDs)
	}
	status, body = call(t, http.MethodPost, guild+"/gate/members/"+approveID+"/review", map[string]any{"action": "reject"}, stack.Cookie)
	must(t, status, body, http.StatusConflict)

	// The Discord button sees the dashboard decision.
	click := componentInteraction(t, domain.GateReviewCustomID("reject", approveID), reviewChannel, &discordgo.Member{
		User:        &discordgo.User{ID: harness.UserID, Username: "acorn"},
		Roles:       []string{harness.AdminRoleID},
		Permissions: domain.PermAdministrator,
	})
	stack.Bot.HandleInteraction(click)
	if reply := mustReply(t, click.ID); reply != "That application was already reviewed." {
		t.Fatalf("button after dashboard %q", reply)
	}

	status, body = call(t, http.MethodPost, guild+"/gate/members/"+rejectID+"/review", map[string]any{"action": "reject"}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if asMap(t, body)["message"] != "Rejected. They were removed." {
		t.Fatalf("reject %s", body)
	}
	if _, ok := stack.Discord.Member(harness.GuildID, rejectID); ok {
		t.Fatal("rejected member is still in the server")
	}
	if post := postByID(t, reviewChannel, rejectPost); len(post.CustomIDs) != 0 {
		t.Fatalf("rejected post kept its buttons %v", post.CustomIDs)
	}

	status, body = call(t, http.MethodGet, guild+"/gate/members/444444444444444489", nil, stack.Cookie)
	must(t, status, body, http.StatusNotFound)
	status, body = call(t, http.MethodPost, guild+"/gate/members/444444444444444489/review", map[string]any{"action": "approve"}, stack.Cookie)
	must(t, status, body, http.StatusNotFound)
	status, body = call(t, http.MethodPost, guild+"/gate/members/"+approveID+"/review", map[string]any{"action": "approve"}, stack.GuestCookie)
	must(t, status, body, http.StatusForbidden)
}

func deleteMessage(t *testing.T, channelID, messageID string) {
	t.Helper()
	if err := stack.Bot.Session().ChannelMessageDelete(channelID, messageID); err != nil {
		t.Fatal(err)
	}
}

// apply joins a member and sends the application form.
func apply(t *testing.T, userID, name, age, answer string) {
	t.Helper()
	stack.Discord.AddMember(harness.GuildID, discordmock.Member{ID: userID, Username: name})
	n := interactionSeq.Add(1)
	id := fmt.Sprintf("9100000000000%05d", n)
	row := func(customID, value string) map[string]any {
		return map[string]any{"type": 1, "components": []any{map[string]any{"type": 4, "custom_id": customID, "value": value}}}
	}
	raw, err := json.Marshal(map[string]any{
		"id": id, "application_id": harness.BotUserID, "type": 5,
		"guild_id": harness.GuildID, "channel_id": harness.GeneralChannelID,
		"token":  fmt.Sprintf("token-%d", n),
		"member": map[string]any{"user": map[string]any{"id": userID, "username": name}, "roles": []string{}, "joined_at": "2026-12-01T00:00:00Z"},
		"data":   map[string]any{"custom_id": "sb:verify", "components": []any{row("age", age), row("q1", answer)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var event discordgo.InteractionCreate
	if err := json.Unmarshal(raw, &event); err != nil {
		t.Fatal(err)
	}
	stack.Bot.HandleInteraction(&event)
	if reply := mustReply(t, id); reply != "Your application is in. A moderator will review it." {
		t.Fatalf("apply %s: %q", name, reply)
	}
}

// reviewPostID finds the review post by its buttons, before a decision removes them.
func reviewPostID(t *testing.T, channelID, userID string) string {
	t.Helper()
	for _, message := range stack.Discord.Messages(channelID) {
		if slices.Contains(message.CustomIDs, domain.GateReviewCustomID("approve", userID)) {
			return message.ID
		}
	}
	t.Fatalf("no review post for %s", userID)
	return ""
}

func postByID(t *testing.T, channelID, id string) discordmock.Message {
	t.Helper()
	for _, message := range stack.Discord.Messages(channelID) {
		if message.ID == id {
			return message
		}
	}
	t.Fatalf("review post %s is gone", id)
	return discordmock.Message{}
}

//go:build e2e

package e2e_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/BoxingOctopusCreative/SquirrelBot/e2e/harness"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/bwmarrin/discordgo"
)

func TestIntroductions(t *testing.T) {
	t.Cleanup(func() { stack.Bot.SetReady(true) })
	guild := "/api/guilds/" + harness.GuildID
	template := introFixture(t)
	_, casesBefore := call(t, http.MethodGet, guild+"/cases", nil, stack.Cookie)

	status, body := call(t, http.MethodPut, guild+"/introductions", map[string]any{
		"enabled": true, "channelName": "", "template": template,
	}, stack.GuestCookie)
	must(t, status, body, http.StatusForbidden)

	stack.Bot.SetReady(false)
	status, body = call(t, http.MethodPut, guild+"/introductions", map[string]any{
		"enabled": true, "channelName": "", "template": template,
	}, stack.Cookie)
	must(t, status, body, http.StatusServiceUnavailable)
	if !strings.Contains(string(body), "The bot is still connecting to Discord.") {
		t.Fatalf("body %s", body)
	}
	stack.Bot.SetReady(true)

	status, body = call(t, http.MethodPut, guild+"/introductions", map[string]any{
		"enabled": true, "channelName": "introductions", "template": "{% for item in items %}{{ item }}{% endfor %}",
	}, stack.Cookie)
	must(t, status, body, http.StatusBadRequest)
	if !strings.Contains(string(body), "for") {
		t.Fatalf("body %s", body)
	}

	decoy := "777777777777777761"
	stack.Discord.AddChannel(harness.GuildID, decoy, "introductions", int(discordgo.ChannelTypeGuildText))
	status, body = call(t, http.MethodPut, guild+"/introductions", map[string]any{
		"enabled": true, "channelName": "", "template": template,
	}, stack.Cookie)
	must(t, status, body, http.StatusBadRequest)
	if !strings.Contains(string(body), "already in use") {
		t.Fatalf("body %s", body)
	}
	stack.Discord.RemoveChannel(decoy)
	status, body = call(t, http.MethodGet, guild+"/introductions", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if asMap(t, body)["enabled"] != false || asMap(t, body)["channelId"] != "" {
		t.Fatalf("rejected save changed settings %s", body)
	}

	status, body = call(t, http.MethodPut, guild+"/introductions", map[string]any{
		"enabled": true, "channelName": "", "template": template,
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	saved := asMap(t, body)
	channelID, _ := saved["channelId"].(string)
	if saved["channelName"] != "introductions" || saved["enabled"] != true || saved["channelMissing"] != false || channelID == "" {
		t.Fatalf("saved %#v", saved)
	}
	send := int64(discordgo.PermissionSendMessages)
	if !stack.Discord.Denies(channelID, harness.GuildID, send) {
		t.Fatal("members can still post")
	}
	if stack.Discord.Denies(channelID, harness.BotRoleID, send) {
		t.Fatal("the bot cannot post")
	}
	if messages := stack.Discord.Messages(channelID); len(messages) != 1 || messages[0].Content != "Introduce yourself." {
		t.Fatalf("button %#v", messages)
	}

	member := introMember(harness.TargetUserID)
	click := componentInteraction(t, domain.IntroCustomID("open", ""), channelID, member)
	stack.Bot.HandleInteraction(click)
	ids := stack.Discord.InteractionCustomIDs(click.ID)
	if !hasCustomID(ids, domain.IntroCustomID("form", "0")) || hasCustomID(ids, "username") || !hasCustomID(ids, "name") {
		t.Fatalf("popup ids %#v", ids)
	}
	if stack.Discord.InteractionTitle(click.ID) != "Introduce Yourself 1/2" {
		t.Fatalf("popup title %q", stack.Discord.InteractionTitle(click.ID))
	}
	blankID, blankEvent := labelModalEvent(t, domain.IntroCustomID("form", "0"), channelID, member, map[string]string{
		"name": "", "age": "20", "gender": "Woman", "pronouns": "she", "sexuality": "Queer",
	})
	stack.Bot.HandleGatewayEvent(blankEvent)
	if mustReply(t, blankID) != "Answer every question." {
		t.Fatalf("blank reply %s", mustReply(t, blankID))
	}
	longID, longEvent := labelModalEvent(t, domain.IntroCustomID("form", "0"), channelID, member, map[string]string{
		"name": strings.Repeat("a", 1501), "age": "20", "gender": "Woman", "pronouns": "she", "sexuality": "Queer",
	})
	stack.Bot.HandleGatewayEvent(longEvent)
	if mustReply(t, longID) != "Each answer must be 1 to 1500 characters." {
		t.Fatalf("long answer %s", mustReply(t, longID))
	}
	if bios, buttons := countIntroPosts(channelID); bios != 0 || buttons != 1 {
		t.Fatalf("posts before a valid introduction: bios %d buttons %d", bios, buttons)
	}

	postIntroduction(t, channelID, harness.TargetUserID, "Fern", "I watch the trail.")
	posts := stack.Discord.Messages(channelID)
	mention := "<@" + harness.TargetUserID + ">"
	if len(posts) != 2 || posts[0].Content != "Introduce yourself." || !strings.Contains(posts[1].Content, "New User Intro: "+mention) || !strings.Contains(posts[1].Content, "**Name:** Fern") || !strings.Contains(posts[1].Content, "**About Me:** I watch the trail.") || len(posts[1].MentionUsers) != 1 || posts[1].MentionUsers[0] != harness.TargetUserID || len(posts[1].MentionParse) != 0 {
		t.Fatalf("posted %#v", posts)
	}
	firstBio := posts[1].ID

	postIntroduction(t, channelID, harness.TargetUserID, "Fern", "I watch the trail.")
	posts = stack.Discord.Messages(channelID)
	if len(posts) != 2 || posts[0].Content != "Introduce yourself." || posts[1].ID == firstBio || !strings.Contains(posts[1].Content, "**Name:** Fern") {
		t.Fatalf("replacement %#v", posts)
	}

	postIntroduction(t, channelID, harness.UserID, "Moss", "I keep the map.")
	if bios, buttons := countIntroPosts(channelID); bios != 2 || buttons != 1 {
		t.Fatalf("two members bios %d buttons %d", bios, buttons)
	}
	if !introHas(channelID, "**Name:** Fern") || !introHas(channelID, "**Name:** Moss") || !introHas(channelID, "New User Intro: <@"+harness.UserID+">") {
		t.Fatal("one member's introduction replaced the other")
	}

	errCh := make(chan error, 2)
	var wg sync.WaitGroup
	for _, userID := range []string{"444444444444444471", "444444444444444472"} {
		wg.Add(1)
		go func(userID string) {
			defer wg.Done()
			errCh <- postIntroductionErr(channelID, userID, userID, "Together.")
		}(userID)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatal(err)
		}
	}
	if bios, buttons := countIntroPosts(channelID); bios != 4 || buttons != 1 {
		t.Fatalf("together bios %d buttons %d", bios, buttons)
	}

	huge := strings.Repeat("a", 1500)
	overID := submitIntroPages(t, channelID, harness.TargetUserID, []map[string]string{
		{"name": "Fern", "age": "20", "gender": "Woman", "pronouns": "she", "sexuality": "Queer"},
		{"location": "Woods", "interests": huge, "about": huge},
	})
	if mustReply(t, overID) != "The introduction must fit in one message." {
		t.Fatalf("fit %s", mustReply(t, overID))
	}
	if bios, _ := countIntroPosts(channelID); bios != 4 {
		t.Fatalf("over-long post changed the channel, bios %d", bios)
	}

	status, body = call(t, http.MethodPut, guild+"/introductions", map[string]any{
		"enabled": true, "channelName": "introductions", "template": "Hello {{name}}",
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if !introHas(channelID, "**Name:** Fern") || introHas(channelID, "Hello Fern") {
		t.Fatal("a template change rewrote a posted introduction")
	}

	var buttonID string
	for _, message := range stack.Discord.Messages(channelID) {
		if message.Content == "Introduce yourself." {
			buttonID = message.ID
		}
	}
	if err := stack.Bot.Session().ChannelMessageDelete(channelID, buttonID); err != nil {
		t.Fatal(err)
	}
	stack.Bot.HandleMessageDelete(&discordgo.MessageDelete{
		Message: &discordgo.Message{ID: buttonID, ChannelID: channelID, GuildID: harness.GuildID},
	})
	posts = stack.Discord.Messages(channelID)
	if _, buttons := countIntroPosts(channelID); buttons != 1 || posts[0].Content != "Introduce yourself." || posts[0].ID == buttonID {
		t.Fatalf("restored button %#v", posts)
	}
	if !introHas(channelID, "**Name:** Fern") {
		t.Fatal("restoring the button changed a posted introduction")
	}

	status, body = call(t, http.MethodPut, guild+"/introductions", map[string]any{
		"enabled": false, "channelName": "introductions", "template": template,
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if asMap(t, body)["enabled"] != false {
		t.Fatalf("off %#v", asMap(t, body))
	}
	if _, buttons := countIntroPosts(channelID); buttons != 0 || !introHas(channelID, "**Name:** Fern") {
		t.Fatal("turning introductions off removed a bio or left the button")
	}
	closed := componentInteraction(t, domain.IntroCustomID("open", ""), channelID, member)
	stack.Bot.HandleInteraction(closed)
	if mustReply(t, closed.ID) != "Introductions are closed." {
		t.Fatalf("closed %s", mustReply(t, closed.ID))
	}

	stack.Discord.RemoveChannel(channelID)
	status, body = call(t, http.MethodGet, guild+"/introductions", nil, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if asMap(t, body)["channelMissing"] != true || asMap(t, body)["template"] != template {
		t.Fatalf("missing %#v", asMap(t, body))
	}
	status, body = call(t, http.MethodPut, guild+"/introductions", map[string]any{
		"enabled": true, "channelName": "introductions", "template": template,
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	rebuilt := asMap(t, body)
	newID, _ := rebuilt["channelId"].(string)
	if rebuilt["channelMissing"] != false || newID == "" || newID == channelID || !stack.Discord.Denies(newID, harness.GuildID, send) {
		t.Fatalf("rebuilt %#v", rebuilt)
	}
	if messages := stack.Discord.Messages(newID); len(messages) != 1 || messages[0].Content != "Introduce yourself." {
		t.Fatalf("rebuilt button %#v", messages)
	}

	voice := stack.Discord.AddChannel(harness.GuildID, "", "lounge", int(discordgo.ChannelTypeGuildVoice))
	status, body = call(t, http.MethodPut, guild+"/introductions", map[string]any{
		"enabled": true, "channelName": "introductions", "channelId": voice, "template": template,
	}, stack.Cookie)
	must(t, status, body, http.StatusBadRequest)
	if !strings.Contains(string(body), "Pick a text channel in this server.") {
		t.Fatalf("body %s", body)
	}

	picked := stack.Discord.AddChannel(harness.GuildID, "", "say-hello", int(discordgo.ChannelTypeGuildText))
	status, body = call(t, http.MethodPut, guild+"/introductions", map[string]any{
		"enabled": true, "channelName": "introductions", "channelId": picked, "template": template,
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if asMap(t, body)["channelId"] != picked {
		t.Fatalf("picked %#v", asMap(t, body))
	}
	if messages := stack.Discord.Messages(picked); len(messages) != 1 || messages[0].Content != "Introduce yourself." {
		t.Fatalf("picked button %#v", messages)
	}
	if _, buttons := countIntroPosts(newID); buttons != 0 {
		t.Fatal("the old channel kept its button")
	}
	if channel, _ := stack.Discord.Channel(picked); channel.Name != "say-hello" || stack.Discord.Denies(picked, harness.GuildID, send) {
		t.Fatalf("a picked channel was renamed or locked %#v", channel)
	}
	status, body = call(t, http.MethodPut, guild+"/introductions", map[string]any{
		"enabled": true, "channelName": "introductions", "channelId": picked, "template": "Hello {{name}}",
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	if channel, _ := stack.Discord.Channel(picked); channel.Name != "say-hello" || stack.Discord.Denies(picked, harness.GuildID, send) {
		t.Fatalf("saving again renamed or locked the picked channel %#v", channel)
	}

	status, body = call(t, http.MethodPut, guild+"/introductions", map[string]any{
		"enabled": true, "channelName": "fresh-intros", "channelId": "", "template": template,
	}, stack.Cookie)
	must(t, status, body, http.StatusOK)
	freshID, _ := asMap(t, body)["channelId"].(string)
	if freshID == "" || freshID == picked || !stack.Discord.Denies(freshID, harness.GuildID, send) {
		t.Fatalf("create after pick %#v", asMap(t, body))
	}
	if _, buttons := countIntroPosts(picked); buttons != 0 {
		t.Fatal("the picked channel kept its button")
	}

	_, casesAfter := call(t, http.MethodGet, guild+"/cases", nil, stack.Cookie)
	if string(casesBefore) != string(casesAfter) {
		t.Fatal("an introduction opened a case")
	}
	for _, message := range stack.Discord.Messages(harness.GeneralChannelID) {
		if strings.Contains(message.Content, "I watch the trail.") {
			t.Fatal("an introduction was copied into another channel")
		}
	}
}

func postIntroduction(t *testing.T, channelID, userID, name, about string) {
	t.Helper()
	if err := postIntroductionErr(channelID, userID, name, about); err != nil {
		t.Fatal(err)
	}
}

func postIntroductionErr(channelID, userID, name, about string) error {
	id, err := submitIntroID(channelID, userID, []map[string]string{
		{"name": name, "age": "20", "gender": "Woman", "pronouns": "she", "sexuality": "Queer"},
		{"location": "Woods", "interests": "Trails", "about": about},
	})
	if err != nil {
		return err
	}
	reply, ok := stack.Discord.InteractionContent(id)
	if !ok || reply != "Your introduction is posted." {
		return fmt.Errorf("post %s: %q", userID, reply)
	}
	return nil
}

func submitIntroPages(t *testing.T, channelID, userID string, pages []map[string]string) string {
	t.Helper()
	id, err := submitIntroID(channelID, userID, pages)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func submitIntroID(channelID, userID string, pages []map[string]string) (string, error) {
	member := introMember(userID)
	click := newComponent(domain.IntroCustomID("open", ""), channelID, member)
	stack.Bot.HandleInteraction(click)
	var lastID string
	for page, fields := range pages {
		if page > 0 {
			cont := customIDWithPrefix(stack.Discord.InteractionCustomIDs(lastID), domain.IntroCustomID("continue", ""))
			if cont == "" {
				return lastID, fmt.Errorf("missing continue for %s", userID)
			}
			click = newComponent(cont, channelID, member)
			stack.Bot.HandleInteraction(click)
		}
		want := fmt.Sprintf("Introduce Yourself %d/%d", page+1, len(pages))
		if got := stack.Discord.InteractionTitle(click.ID); got != want {
			return lastID, fmt.Errorf("popup title %q", got)
		}
		event, err := newModal(domain.IntroCustomID("form", fmt.Sprintf("%d", page)), channelID, member, fields)
		if err != nil {
			return lastID, err
		}
		lastID = event.id
		stack.Bot.HandleGatewayEvent(event.event)
	}
	return lastID, nil
}

func newComponent(customID, channelID string, member *discordgo.Member) *discordgo.InteractionCreate {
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

type introModal struct {
	id    string
	event *discordgo.Event
}

func newModal(customID, channelID string, member *discordgo.Member, fields map[string]string) (introModal, error) {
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
		return introModal{}, err
	}
	return introModal{id: id, event: &discordgo.Event{Type: "INTERACTION_CREATE", RawData: raw}}, nil
}

func introMember(userID string) *discordgo.Member {
	return &discordgo.Member{
		User:  &discordgo.User{ID: userID, Username: introUsername(userID)},
		Roles: []string{harness.MemberRoleID},
	}
}

func introUsername(userID string) string {
	switch userID {
	case harness.TargetUserID:
		return "fern_user"
	case harness.UserID:
		return "moss_user"
	default:
		return "member"
	}
}

func introFixture(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for range 6 {
		path := filepath.Join(dir, "server-intro-example.md")
		body, err := os.ReadFile(path)
		if err == nil {
			return string(body)
		}
		dir = filepath.Dir(dir)
	}
	t.Fatal("server-intro-example.md is missing")
	return ""
}

func countIntroPosts(channelID string) (bios, buttons int) {
	for _, message := range stack.Discord.Messages(channelID) {
		switch {
		case message.Content == "Introduce yourself.":
			buttons++
		case strings.Contains(message.Content, "**Name:**") || strings.Contains(message.Content, "New User Intro"):
			bios++
		}
	}
	return bios, buttons
}

func introHas(channelID, text string) bool {
	for _, message := range stack.Discord.Messages(channelID) {
		if strings.Contains(message.Content, text) {
			return true
		}
	}
	return false
}

func hasCustomID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func customIDWithPrefix(ids []string, prefix string) string {
	for _, id := range ids {
		if strings.HasPrefix(id, prefix) && id != prefix {
			return id
		}
	}
	return ""
}

func mustReply(t *testing.T, id string) string {
	t.Helper()
	reply, ok := stack.Discord.InteractionContent(id)
	if !ok {
		t.Fatalf("no reply for %s", id)
	}
	return reply
}

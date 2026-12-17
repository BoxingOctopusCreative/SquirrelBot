//go:build e2e

package e2e_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/BoxingOctopusCreative/SquirrelBot/e2e/harness"
	"github.com/bwmarrin/discordgo"
)

const drinkWaterScript = `-- !drinkwater [every] [message], or !drinkwater stop
if args[1] == "stop" then
  stopTimers()
  return timers > 0 and "Okay, no more reminders." or "You had no reminders running."
end
local wait, text = "1h", argsText
if args[1] and args[1]:match("^%d[%dwdhms]*$") then
  wait = args[1]
  text = argsText:sub(#wait + 1)
end
text = text:gsub("^%s+", ""):gsub('^"(.*)"$', "%1")
if text == "" then text = "Time to drink some water!" end
stopTimers()
every(wait, text)
return "I'll DM you every " .. wait .. "."`

func TestCommandTimers(t *testing.T) {
	g := newGuild(t)
	ctx := context.Background()
	setPrefix(t, g, "!")
	status, body := call(t, http.MethodPost, "/api/guilds/"+g.ID+"/commands", map[string]any{
		"name": "drinkwater", "response": drinkWaterScript, "roleIds": []string{},
	}, g.Cookie)
	must(t, status, body, http.StatusCreated)

	var sent int
	run := func(content string) {
		t.Helper()
		sent++
		stack.Bot.HandleMessage(&discordgo.MessageCreate{Message: &discordgo.Message{
			ID: fmt.Sprintf("9100000000001%05d", sent), GuildID: g.ID, ChannelID: g.GeneralChannelID,
			Content: content,
			Author:  &discordgo.User{ID: harness.TargetUserID, Username: harness.TargetUsername},
			Member:  &discordgo.Member{Roles: []string{g.MemberRoleID}},
		}})
	}
	lastReply := func() string {
		messages := stack.Discord.Messages(g.GeneralChannelID)
		if len(messages) == 0 {
			return ""
		}
		return messages[0].Content
	}
	timerCount := func() int {
		t.Helper()
		status, body := call(t, http.MethodGet, "/api/guilds/"+g.ID+"/commands", nil, g.Cookie)
		must(t, status, body, http.StatusOK)
		var out struct {
			Commands []struct {
				Name   string `json:"name"`
				Timers int    `json:"timers"`
			} `json:"commands"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatal(err)
		}
		for _, c := range out.Commands {
			if c.Name == "drinkwater" {
				return c.Timers
			}
		}
		t.Fatal("drinkwater is not listed")
		return 0
	}
	reminders := func() []string {
		out := []string{}
		for _, m := range stack.Discord.DMs(harness.TargetUserID) {
			if strings.Contains(m.Content, "!drinkwater in") {
				out = append(out, m.Content)
			}
		}
		return out
	}

	run(`!drinkwater 1h "Don't forget to drink water!"`)
	if got := lastReply(); got != "I'll DM you every 1h." {
		t.Fatalf("reply: %q", got)
	}
	if n := timerCount(); n != 1 {
		t.Fatalf("timers after starting: %d", n)
	}

	stack.Bot.RunDueCommandTimers(ctx)
	if got := reminders(); len(got) != 0 {
		t.Fatalf("a timer fired early: %q", got)
	}
	if err := stack.MakeCommandTimersDue(ctx, g.ID); err != nil {
		t.Fatal(err)
	}
	stack.Bot.RunDueCommandTimers(ctx)
	got := reminders()
	if len(got) != 1 || !strings.HasPrefix(got[0], "Don't forget to drink water!\n-# Repeating reminder from !drinkwater") {
		t.Fatalf("reminder DMs: %q", got)
	}
	// A repeating timer moves on to its next time rather than firing again at once.
	stack.Bot.RunDueCommandTimers(ctx)
	if n := len(reminders()); n != 1 {
		t.Fatalf("the timer fired %d times without waiting", n)
	}
	if n := timerCount(); n != 1 {
		t.Fatalf("repeating timer did not keep running: %d", n)
	}

	run("!drinkwater 2h stay wet")
	if n := timerCount(); n != 1 {
		t.Fatalf("starting again should replace the timer, have %d", n)
	}

	run("!drinkwater stop")
	if got := lastReply(); got != "Okay, no more reminders." {
		t.Fatalf("stop reply: %q", got)
	}
	if n := timerCount(); n != 0 {
		t.Fatalf("timers after stop: %d", n)
	}

	run("!drinkwater 30m")
	status, body = call(t, http.MethodDelete, "/api/guilds/"+g.ID+"/commands/drinkwater/timers", nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	if !strings.Contains(string(body), `"stopped":1`) {
		t.Fatalf("stop from the dashboard: %s", body)
	}

	run("!drinkwater 1m")
	if got := lastReply(); !strings.Contains(got, "at least 5m") {
		t.Fatalf("a too-short repeat should explain the limit, got %q", got)
	}
}

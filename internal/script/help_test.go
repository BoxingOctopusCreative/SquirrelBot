package script

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"
)

var helpSample = regexp.MustCompile("lang: 'lua',\\s*code: `([^`]*)`")

// TestHelpSamples runs every Lua sample on the Help page, so a sample that
// stops working fails here before someone pastes it.
func TestHelpSamples(t *testing.T) {
	page, err := os.ReadFile("../../web/src/lib/help.ts")
	if err != nil {
		t.Fatal(err)
	}
	samples := helpSample.FindAllStringSubmatch(string(page), -1)
	if len(samples) == 0 {
		t.Fatal("no Lua samples found in help.ts")
	}
	runs := []struct {
		// match picks the sample by a piece of its text.
		match    string
		argsText string
		mentions []Member
		timers   int
		want     []Effect
	}{
		{match: "-- !hello", want: []Effect{{Op: OpReply, Value: "Hi Ada, welcome to Canopy!"}}},
		{match: "-- !roll", argsText: "1", want: []Effect{{Op: OpReply, Value: "Pick a number from 2 to 1000."}}},
		{match: "-- !roll", argsText: "20", want: []Effect{{Op: OpReply}}},
		{match: "-- !roll", want: []Effect{{Op: OpReply}}},
		{match: "-- !rules", want: []Effect{{Op: OpReply}}},
		{match: "Movie night", want: []Effect{{Op: OpReply, Value: "Movie night is on!"}}},
		{match: "-- !intro", argsText: "chess", want: []Effect{{Op: OpReply, Value: "Hi Ada, welcome to Canopy!\nSo you play Chess. Nice!\n"}}},
		{match: "-- !intro", want: []Effect{{Op: OpReply, Value: "Hi Ada, welcome to Canopy!\nWhat do you play? Try !intro chess\n"}}},
		{match: "-- !hug", want: []Effect{{Op: OpReply, Value: "Mention someone to hug, like !hug @Birch"}}},
		{match: "-- !hug", argsText: "<@7>", mentions: []Member{{ID: "7", Name: "birch", Display: "Birch"}}, want: []Effect{
			{Op: OpReply, Value: "Ada hugs Birch!"},
			{Op: OpDM, Value: "Ada sent you a hug!", Target: "7"},
		}},
		{match: "-- !gamer", want: []Effect{{Op: OpAddRole, Value: "42"}, {Op: OpReact, Value: "✅"}}},
		{match: "-- !gamer", argsText: "off", want: []Effect{{Op: OpRemoveRole, Value: "42"}, {Op: OpReact, Value: "👋"}}},
		{match: "-- !remindme", want: []Effect{{Op: OpReply, Value: "Try !remindme 2h Take out the trash"}}},
		{match: "-- !remindme", argsText: "2h Take out the trash", want: []Effect{
			{Op: OpTimer, Value: "Take out the trash", Seconds: 7200},
			{Op: OpReply, Value: "Okay, I'll DM you in 2h."},
		}},
		{match: "-- !drinkwater", want: []Effect{
			{Op: OpTimer, Value: "Time to drink some water!", Seconds: 3600, Repeat: true},
			{Op: OpReply},
		}},
		{match: "-- !drinkwater", timers: 1, want: []Effect{{Op: OpReply, Value: "Already on. Use !drinkwater stop to end it."}}},
		{match: "-- !drinkwater", argsText: "stop", timers: 1, want: []Effect{{Op: OpStopTimers}, {Op: OpReply, Value: "Okay, no more reminders."}}},
	}
	covered := make([]bool, len(samples))
	for _, run := range runs {
		index := -1
		for i, sample := range samples {
			if strings.Contains(sample[1], run.match) {
				index = i
			}
		}
		if index < 0 {
			t.Errorf("%s: no sample in help.ts", run.match)
			continue
		}
		covered[index] = true
		got, err := Run(context.Background(), Input{
			Kind: KindLua, Source: samples[index][1], Prefix: "!",
			Args: strings.Fields(run.argsText), ArgsText: run.argsText,
			AuthorID: "1", AuthorName: "ada", AuthorDisplay: "Ada", GuildID: "2", GuildName: "Canopy",
			Allowed: []Role{{ID: "42", Name: "Gamer"}}, Mentions: run.mentions, Timers: run.timers,
		})
		if err != nil {
			t.Errorf("%s %q: %v", run.match, run.argsText, err)
			continue
		}
		if len(got) != len(run.want) {
			t.Errorf("%s %q: got %+v", run.match, run.argsText, got)
			continue
		}
		for i, want := range run.want {
			effect := got[i]
			if effect.Op != want.Op || effect.Target != want.Target || effect.Seconds != want.Seconds || effect.Repeat != want.Repeat ||
				(want.Value != "" && effect.Value != want.Value) {
				t.Errorf("%s %q: effect %d is %+v, want %+v", run.match, run.argsText, i, effect, want)
			}
		}
	}
	for i, ok := range covered {
		if !ok {
			t.Errorf("no run covers this sample:\n%s", samples[i][1])
		}
	}
}

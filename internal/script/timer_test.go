package script

import (
	"context"
	"strings"
	"testing"
)

const drinkWater = `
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
return "I'll DM you every " .. wait .. "."
`

func TestEveryStartsARepeatingTimer(t *testing.T) {
	effects, err := Run(context.Background(), Input{
		Kind: KindLua, Source: drinkWater,
		Args: []string{"1h", `"Don't`, "forget", "to", "drink", `water!"`}, ArgsText: `1h "Don't forget to drink water!"`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(effects) != 3 || effects[0].Op != OpStopTimers || effects[1].Op != OpTimer || effects[2].Op != OpReply {
		t.Fatalf("%+v", effects)
	}
	timer := effects[1]
	if !timer.Repeat || timer.Seconds != 3600 || timer.Value != "Don't forget to drink water!" {
		t.Fatalf("timer: %+v", timer)
	}
}

func TestEveryDefaultsWithoutADuration(t *testing.T) {
	effects, err := Run(context.Background(), Input{Kind: KindLua, Source: drinkWater, Args: []string{"hydrate", "now"}, ArgsText: "hydrate now"})
	if err != nil {
		t.Fatal(err)
	}
	if len(effects) != 3 || effects[1].Seconds != 3600 || effects[1].Value != "hydrate now" {
		t.Fatalf("%+v", effects)
	}
}

func TestStopTimersSeesTheCount(t *testing.T) {
	effects, err := Run(context.Background(), Input{Kind: KindLua, Source: drinkWater, Args: []string{"stop"}, ArgsText: "stop", Timers: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(effects) != 2 || effects[0].Op != OpStopTimers || effects[1].Value != "Okay, no more reminders." {
		t.Fatalf("%+v", effects)
	}
}

func TestRemindIsOneOffAndTakesSeconds(t *testing.T) {
	effects, err := Run(context.Background(), Input{Kind: KindLua, Source: `remind(90, { title = "Stretch" })`})
	if err != nil {
		t.Fatal(err)
	}
	if len(effects) != 1 || effects[0].Repeat || effects[0].Seconds != 90 || len(effects[0].Embeds) != 1 {
		t.Fatalf("%+v", effects)
	}
}

func TestTimerLimits(t *testing.T) {
	cases := map[string]string{
		`every("1m", "too often")`:           "at least 5m",
		`remind(10, "too soon")`:             "at least 1m",
		`remind("400d", "too late")`:         "366 days",
		`remind(1e300, "too late")`:          "366 days",
		`remind("soon", "x")`:                "duration",
		`remind("1h", "")`:                   "empty",
		`remind("1h", "a") every("1h", "b")`: "one timer per run",
		`remind({}, "x")`:                    "wait like",
	}
	for source, want := range cases {
		_, err := Run(context.Background(), Input{Kind: KindLua, Source: source})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", source, err, want)
		}
	}
}

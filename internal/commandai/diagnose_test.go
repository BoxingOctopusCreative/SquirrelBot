package commandai

import (
	"context"
	"strings"
	"testing"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/script"
)

func TestDiagnoseReportsEffects(t *testing.T) {
	d := Diagnose(context.Background(), `
addRole("Members")
react("✅")
reply("Hi " .. (args[1] or "there"))`, TestInput{Args: "pal", Roles: []script.Role{{ID: "9", Name: "Members"}}})
	if !d.Check.OK || !d.Run.OK {
		t.Fatalf("%+v", d)
	}
	got := strings.Join(d.Run.Effects, "\n")
	for _, want := range []string{`Added the role "Members"`, "Reacted with ✅", `Replied: "Hi pal"`} {
		if !strings.Contains(got, want) {
			t.Errorf("effects %q miss %q", got, want)
		}
	}
}

func TestDiagnoseCatchesHallucinatedFunction(t *testing.T) {
	// A model inventing an API is the usual way a generated command breaks.
	d := Diagnose(context.Background(), `sendMessage(channelId, "hi")`, TestInput{})
	if d.Run.OK || strings.Contains(d.Run.Error, "traceback") || !strings.HasPrefix(d.Run.Error, "line 1:") {
		t.Fatalf("want a short run error: %+v", d.Run)
	}
	if d.Check.OK || !strings.Contains(strings.Join(d.Check.Problems, " "), "sendMessage does not exist") {
		t.Fatalf("the checker should name sendMessage: %+v", d.Check)
	}
	text := d.promptText()
	if !strings.Contains(text, "It failed with this error") || !strings.Contains(text, "(no arguments)") {
		t.Fatalf("prompt text: %s", text)
	}
}

func TestDiagnoseUsesMentionsFromArgs(t *testing.T) {
	d := Diagnose(context.Background(), `dm("hey", mentions[1].id)`, TestInput{Args: "<@123456789012>"})
	if !d.Run.OK || !strings.Contains(strings.Join(d.Run.Effects, ""), "mentioned member") {
		t.Fatalf("%+v", d.Run)
	}
}

func TestSystemPromptForEditing(t *testing.T) {
	d := Diagnose(context.Background(), `return nope()`, TestInput{})
	prompt := SystemPrompt(Context{Prefix: "?", CommandName: "greet", Script: "return nope()", Diagnosis: &d})
	for _, want := range []string{"saved command `?greet`", "test-ran that editor script", "It failed with this error"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt is missing %q", want)
		}
	}
}

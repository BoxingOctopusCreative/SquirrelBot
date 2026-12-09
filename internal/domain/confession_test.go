package domain

import (
	"strings"
	"testing"
)

func TestCleanConfession(t *testing.T) {
	got, err := CleanConfession("  I ate the last acorn.  ")
	if err != nil || got != "I ate the last acorn." {
		t.Fatalf("trim: %q %v", got, err)
	}
	got, err = CleanConfession("hello @everyone and @HERE")
	if err != nil || strings.Contains(got, "@everyone") || strings.Contains(got, "@HERE") {
		t.Fatalf("broadcast: %q %v", got, err)
	}
	if _, err := CleanConfession("  \n  "); err == nil {
		t.Fatal("blank confession should fail")
	}
	if _, err := CleanConfession(strings.Repeat("a", MaxConfession+1)); err == nil {
		t.Fatal("long confession should fail")
	}
	got, err = CleanConfession("ok\u200b")
	if err != nil || got != "ok" {
		t.Fatalf("invisible: %q %v", got, err)
	}
}

func TestCleanPoll(t *testing.T) {
	got, err := CleanPoll("  Tea or coffee?  ", "Tea\n\nCoffee")
	if err != nil || got != "Tea or coffee?\n- Tea\n- Coffee" {
		t.Fatalf("poll: %q %v", got, err)
	}
	if _, err := CleanPoll("", "Tea\nCoffee"); err == nil {
		t.Fatal("blank question should fail")
	}
	if _, err := CleanPoll("Tea or coffee?", "Tea"); err == nil {
		t.Fatal("one choice should fail")
	}
	if _, err := CleanPoll("hello @everyone", "Tea\nCoffee"); err != nil || strings.Contains(mustPoll(t, "hello @everyone", "Tea\nCoffee"), "@everyone") {
		t.Fatal("broadcast ping should be neutralized")
	}
}

func mustPoll(t *testing.T, question, options string) string {
	t.Helper()
	got, err := CleanPoll(question, options)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestValidateConfessionChannels(t *testing.T) {
	if err := ValidateConfessionChannels("", "", ""); err != nil {
		t.Fatal(err)
	}
	review := "777777777777777771"
	public := "777777777777777772"
	logID := "777777777777777773"
	if err := ValidateConfessionChannels(review, public, logID); err != nil {
		t.Fatal(err)
	}
	if err := ValidateConfessionChannels(review, review, ""); err == nil {
		t.Fatal("the same channel should fail")
	}
	if err := ValidateConfessionChannels(review, public, review); err == nil {
		t.Fatal("the log channel should not match review")
	}
	if err := ValidateConfessionChannels(review, public, public); err == nil {
		t.Fatal("the log channel should not match the public channel")
	}
	if err := ValidateConfessionChannels("nope", "", ""); err == nil {
		t.Fatal("bad review id should fail")
	}
	if err := ValidateConfessionChannels(review, public, "nope"); err == nil {
		t.Fatal("bad log id should fail")
	}
}

func TestParseConfessionAction(t *testing.T) {
	action, id, ok := ParseConfessionAction(ConfessionCustomID("approve", 42))
	if !ok || action != "approve" || id != 42 {
		t.Fatalf("approve: %s %d %v", action, id, ok)
	}
	action, id, ok = ParseConfessionAction(ConfessionCustomID("reject", 7))
	if !ok || action != "reject" || id != 7 {
		t.Fatalf("reject: %s %d %v", action, id, ok)
	}
	if _, _, ok := ParseConfessionAction("sb:verify"); ok {
		t.Fatal("other buttons are not confessions")
	}
	if _, _, ok := ParseConfessionAction("sb:confess:approve:0"); ok {
		t.Fatal("id 0 should fail")
	}
	if _, _, ok := ParseConfessionAction("sb:confess:drop:4"); ok {
		t.Fatal("unknown action should fail")
	}
}

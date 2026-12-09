package discord

import "testing"

func TestReactionAPIEmoji(t *testing.T) {
	if got := reactionAPIEmoji("🔥"); got != "🔥" {
		t.Fatalf("unicode %q", got)
	}
	if got := reactionAPIEmoji("acorn:123456789012345678"); got != "acorn%3A123456789012345678" {
		t.Fatalf("custom %q", got)
	}
}

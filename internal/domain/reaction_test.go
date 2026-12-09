package domain

import (
	"strings"
	"testing"
)

func TestApplyReaction(t *testing.T) {
	bindings := []ReactionBinding{
		{Emoji: "🍎", RoleID: "red"},
		{Emoji: "🍋", RoleID: "yellow"},
	}

	role, grant, ok := ApplyReaction(bindings, "🍎", true)
	if !ok || !grant || role != "red" {
		t.Fatalf("add got %s grant=%v ok=%v", role, grant, ok)
	}
	role, grant, ok = ApplyReaction(bindings, "🍎", false)
	if !ok || grant || role != "red" {
		t.Fatalf("remove got %s grant=%v ok=%v", role, grant, ok)
	}
	if _, _, ok := ApplyReaction(bindings, "🍌", true); ok {
		t.Fatal("unknown emoji should not match")
	}

	custom := []ReactionBinding{{Emoji: "acorn:123456789012345678", RoleID: "helpers"}}
	role, grant, ok = ApplyReaction(custom, "acorn:123456789012345678", true)
	if !ok || !grant || role != "helpers" {
		t.Fatalf("custom emoji got %s grant=%v ok=%v", role, grant, ok)
	}
	role, grant, ok = ApplyReaction(custom, "renamed:123456789012345678", true)
	if !ok || !grant || role != "helpers" {
		t.Fatalf("renamed custom emoji got %s grant=%v ok=%v", role, grant, ok)
	}
	if _, _, ok := ApplyReaction(custom, "acorn:123456789012345679", true); ok {
		t.Fatal("a different server emoji should not match")
	}
}

func TestMayPickUp(t *testing.T) {
	cases := []struct {
		name         string
		member       []string
		allow, block []string
		want         bool
	}{
		{"no lists", []string{"a"}, nil, nil, true},
		{"no roles and no lists", nil, nil, nil, true},
		{"allowed", []string{"a", "b"}, []string{"b"}, nil, true},
		{"not on allow list", []string{"a"}, []string{"b"}, nil, false},
		{"no roles with allow list", nil, []string{"b"}, nil, false},
		{"blocked", []string{"a", "x"}, nil, []string{"x"}, false},
		{"block wins over allow", []string{"b", "x"}, []string{"b"}, []string{"x"}, false},
		{"block list misses", []string{"a"}, nil, []string{"x"}, true},
	}
	for _, tc := range cases {
		if got := MayPickUp(tc.member, tc.allow, tc.block); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestCleanReactionSet(t *testing.T) {
	body, title, err := CleanReactionSet("  Pick your **DM** preference.\n\n@everyone ", " Roles\nhere ", 0x5865F2)
	if err != nil {
		t.Fatal(err)
	}
	if body != "Pick your **DM** preference.\n\n@ everyone" {
		t.Fatalf("body %q", body)
	}
	if title != "Roles here" {
		t.Fatalf("title %q", title)
	}
	if _, _, err := CleanReactionSet(strings.Repeat("a", MaxReactionBody+1), "", 0); err == nil {
		t.Fatal("long body should fail")
	}
	if _, _, err := CleanReactionSet("", strings.Repeat("t", MaxReactionTitle+1), 0); err == nil {
		t.Fatal("long title should fail")
	}
	if _, _, err := CleanReactionSet("", "", MaxEmbedColor+1); err == nil {
		t.Fatal("bad color should fail")
	}
	if _, _, err := CleanReactionSet("", "", -1); err == nil {
		t.Fatal("negative color should fail")
	}
}

func TestReactionPanelView(t *testing.T) {
	lines := []ReactionLine{
		{Emoji: "🍎", RoleName: "Member"},
		{Emoji: "canopy:123456789012345678", RoleName: "@everyone"},
		{Emoji: "spark:123456789012345679", RoleName: "Boosters", Animated: true},
	}
	view := ReactionPanelView("", "Ignored", 0xFF0000, false, lines)
	if view.Embed || view.Title != "" || view.Color != 0 {
		t.Fatalf("plain view carries embed fields: %+v", view)
	}
	if !strings.HasPrefix(view.Text, DefaultReactionBody+"\n\n🍎 Member") {
		t.Fatalf("default body: %s", view.Text)
	}
	if !strings.Contains(view.Text, "<:canopy:123456789012345678> @\u200beveryone") {
		t.Fatalf("custom emoji line: %s", view.Text)
	}
	if !strings.Contains(view.Text, "<a:spark:123456789012345679> Boosters") {
		t.Fatalf("animated emoji line: %s", view.Text)
	}

	view = ReactionPanelView("Pick your spaces.", "Spaces", 0x00FF00, true, lines)
	if !view.Embed || view.Title != "Spaces" || view.Color != 0x00FF00 {
		t.Fatalf("embed view: %+v", view)
	}
	if !strings.HasPrefix(view.Text, "Pick your spaces.\n\n🍎 Member") {
		t.Fatalf("custom body: %s", view.Text)
	}

	if view := ReactionPanelView("Only text.", "", 0, false, nil); view.Text != "Only text." {
		t.Fatalf("no lines: %q", view.Text)
	}

	long := strings.Repeat("a", 3000)
	if n := len([]rune(ReactionPanelView(long, "", 0, false, nil).Text)); n != MaxDiscordContent {
		t.Fatalf("plain limit %d", n)
	}
	if n := len([]rune(ReactionPanelView(long, "", 0, true, nil).Text)); n != 3000 {
		t.Fatalf("embed kept %d", n)
	}
}

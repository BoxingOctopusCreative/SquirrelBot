package domain

import "testing"

func TestLockedRules(t *testing.T) {
	const (
		guild, bot       = "1", "2"
		staff, chatty    = "10", "11"
		muted, moderator = "12", "13"
		friend           = "20"
	)
	before := []ChannelRule{
		{ID: guild, Allow: PermSendMessages, Deny: PermManageMessages},
		{ID: chatty, Allow: PermViewChannel | ChannelLockPerms | PermManageMessages},
		{ID: muted, Deny: PermSendMessages},
		{ID: staff, Deny: PermSendMessages},
		{ID: friend, Member: true, Allow: PermViewChannel | PermSendMessages},
	}
	base := PermViewChannel | ChannelLockPerms
	can := func(rules []ChannelRule, user string, roles ...string) int64 {
		items := make([]Overwrite, 0, len(rules))
		for _, rule := range rules {
			items = append(items, Overwrite{ID: rule.ID, Allow: rule.Allow, Deny: rule.Deny})
		}
		return ChannelPermissions(base, guild, user, roles, items)
	}
	people := []struct {
		name    string
		user    string
		roles   []string
		allowed bool
	}{
		{"everyone", "", nil, false},
		{"a role with its own allow", "", []string{chatty}, false},
		{"a member with their own allow", friend, nil, false},
		{"a configured role that was denied", "", []string{staff}, true},
		{"a configured role with no rule", "", []string{moderator}, true},
		{"a configured role next to a muted one", "", []string{moderator, muted}, true},
		{"the bot", bot, nil, true},
	}
	for _, archive := range []bool{false, true} {
		rules := LockedRules(before, guild, bot, []string{staff, moderator, guild}, archive)
		if !RulesLocked(rules, guild) {
			t.Fatalf("archive %v: not locked", archive)
		}
		for _, who := range people {
			bits := can(rules, who.user, who.roles...)
			want := int64(0)
			if who.allowed {
				want = ChannelLockPerms
			}
			if got := bits & ChannelLockPerms; got != want {
				t.Errorf("archive %v: %s has %b", archive, who.name, got)
			}
			if got := bits&PermViewChannel != 0; got != (who.allowed || !archive) {
				t.Errorf("archive %v: %s can see it: %v", archive, who.name, got)
			}
		}
		if rules[0].Deny&PermManageMessages == 0 || rules[1].Allow&PermManageMessages == 0 {
			t.Errorf("archive %v: unrelated permissions changed: %+v", archive, rules)
		}
	}
	if before[1].Allow&PermSendMessages == 0 || RulesLocked(before, guild) {
		t.Error("the saved rules were changed")
	}
}

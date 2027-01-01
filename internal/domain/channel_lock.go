package domain

// ChannelLockPerms is everything a locked channel takes away from members.
const ChannelLockPerms = PermSendMessages | PermAddReactions |
	PermCreatePublicThreads | PermCreatePrivateThreads | PermSendInThreads

// MaxLockRoles is how many roles can keep talking in a locked channel.
const MaxLockRoles = 25

// ChannelRule is a channel overwrite as Discord stores it. Member is true when ID is a
// member and false when it is a role.
type ChannelRule struct {
	ID     string `json:"id"`
	Member bool   `json:"member,omitempty"`
	Allow  int64  `json:"allow"`
	Deny   int64  `json:"deny"`
}

// LockedRules works out a channel's overwrites while it is locked, or archived, from the
// ones it had before. In Discord an allow for a role or a member beats the deny for
// everyone, so those allows go too. Anything a rule says about other permissions stays.
// The bot gets its own rule so it can still see the channel and undo the change.
func LockedRules(before []ChannelRule, guildID, botID string, allowed []string, archive bool) []ChannelRule {
	perms := ChannelLockPerms
	if archive {
		perms |= PermViewChannel
	}
	out := make([]ChannelRule, 0, len(before)+len(allowed)+2)
	at := map[string]int{}
	for _, rule := range before {
		rule.Allow &^= perms
		at[rule.ID] = len(out)
		out = append(out, rule)
	}
	edit := func(id string, member bool) *ChannelRule {
		index, ok := at[id]
		if !ok {
			index = len(out)
			at[id] = index
			out = append(out, ChannelRule{ID: id, Member: member})
		}
		return &out[index]
	}
	edit(guildID, false).Deny |= perms
	for _, id := range allowed {
		if id == guildID {
			continue
		}
		rule := edit(id, false)
		rule.Allow |= perms
		rule.Deny &^= perms
	}
	own := edit(botID, true)
	own.Allow |= ChannelLockPerms | PermViewChannel
	own.Deny &^= ChannelLockPerms | PermViewChannel
	return out
}

// RulesLocked reports whether everyone is still kept from talking in a channel. It is
// false after someone undoes a lock by hand.
func RulesLocked(rules []ChannelRule, guildID string) bool {
	for _, rule := range rules {
		if rule.ID == guildID {
			return rule.Deny&ChannelLockPerms == ChannelLockPerms
		}
	}
	return false
}

package domain

import (
	"errors"
	"time"
)

// MaxMuteMembers is how many members one /mute or /unmute can name.
const MaxMuteMembers = 10

// MutePrior is what a member's own rule in a channel said about talking before a mute.
type MutePrior struct {
	UserID  string
	Existed bool
	Allow   int64
	Deny    int64
}

// ValidateMute checks a timed mute. ParseDuration already sets the longest one.
func ValidateMute(length time.Duration) error {
	if length < time.Minute {
		return errors.New("a mute has to last at least 1 minute")
	}
	return nil
}

// StripMutes takes mutes out of a channel's rules, leaving what it would have without
// them. A permission the member's rule no longer denies was changed by someone since, so
// that change stands.
func StripMutes(rules []ChannelRule, priors []MutePrior) []ChannelRule {
	before := map[string]MutePrior{}
	for _, prior := range priors {
		before[prior.UserID] = prior
	}
	out := make([]ChannelRule, 0, len(rules))
	for _, rule := range rules {
		if prior, ok := before[rule.ID]; ok && rule.Member {
			bits := rule.Deny & ChannelLockPerms
			rule.Deny = rule.Deny&^bits | prior.Deny&bits
			rule.Allow |= prior.Allow & bits
			if !prior.Existed && rule.Allow == 0 && rule.Deny == 0 {
				continue
			}
		}
		out = append(out, rule)
	}
	return out
}

// ApplyMutes adds mutes to rules that have none. A deny for the Muted role loses to any
// role or member allow, so the members in userIDs also get their own deny, which beats
// every role. It returns what each of those members' rules said before.
func ApplyMutes(rules []ChannelRule, roleID string, userIDs []string) ([]ChannelRule, []MutePrior) {
	out := append(make([]ChannelRule, 0, len(rules)+len(userIDs)+1), rules...)
	mute := func(id string, member bool) MutePrior {
		for index := range out {
			if rule := &out[index]; rule.ID == id && rule.Member == member {
				prior := MutePrior{UserID: id, Existed: true, Allow: rule.Allow & ChannelLockPerms, Deny: rule.Deny & ChannelLockPerms}
				rule.Allow &^= ChannelLockPerms
				rule.Deny |= ChannelLockPerms
				return prior
			}
		}
		out = append(out, ChannelRule{ID: id, Member: member, Deny: ChannelLockPerms})
		return MutePrior{UserID: id}
	}
	if roleID != "" {
		mute(roleID, false)
	}
	priors := make([]MutePrior, 0, len(userIDs))
	for _, id := range userIDs {
		priors = append(priors, mute(id, true))
	}
	return out, priors
}

// Overwrites turns channel rules into the form ChannelPermissions reads.
func Overwrites(rules []ChannelRule) []Overwrite {
	out := make([]Overwrite, 0, len(rules))
	for _, rule := range rules {
		out = append(out, Overwrite{ID: rule.ID, Allow: rule.Allow, Deny: rule.Deny})
	}
	return out
}

package discord

import (
	"encoding/json"
	"testing"
)

func TestChangedSetup(t *testing.T) {
	cases := []struct{ kind, raw, want string }{
		{"CHANNEL_DELETE", `{"id":"5","guild_id":"1"}`, "1"},
		{"GUILD_ROLE_UPDATE", `{"guild_id":"1","role":{"id":"5"}}`, "1"},
		{"GUILD_MEMBER_UPDATE", `{"guild_id":"1","user":{"id":"bot"}}`, "1"},
		{"GUILD_MEMBER_UPDATE", `{"guild_id":"1","user":{"id":"member"}}`, ""},
		{"MESSAGE_CREATE", `{"guild_id":"1"}`, ""},
		{"CHANNEL_CREATE", `nonsense`, ""},
	}
	for _, tc := range cases {
		if got := changedSetup(tc.kind, json.RawMessage(tc.raw), "bot"); got != tc.want {
			t.Errorf("%s %s: got %q, want %q", tc.kind, tc.raw, got, tc.want)
		}
	}
}

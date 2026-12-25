package domain

import (
	"testing"
	"time"
)

func TestDetectAutomod(t *testing.T) {
	cfg := AutomodConfig{
		Enabled:       true,
		BlockInvites:  true,
		MentionLimit:  3,
		CapsPercent:   70,
		CapsMinLength: 8,
		BadWords:      []string{"slur"},
	}
	if _, ok := DetectAutomod("join discord.gg/acorns", 0, 0, false, cfg); !ok {
		t.Fatal("expected invite hit")
	}
	if _, ok := DetectAutomod("see discord.com/channels/1/2", 0, 0, false, cfg); ok {
		t.Fatal("server links are not invites")
	}
	if _, ok := DetectAutomod("hello @a @b @c @d", 4, 0, false, cfg); !ok {
		t.Fatal("expected mention hit")
	}
	if _, ok := DetectAutomod("THIS IS ALL SHOUTING NOW", 0, 0, false, cfg); !ok {
		t.Fatal("expected caps hit")
	}
	if _, ok := DetectAutomod("a slur in the middle", 0, 0, false, cfg); !ok {
		t.Fatal("expected word hit")
	}
	if _, ok := DetectAutomod("slurring is a different word", 0, 0, false, cfg); ok {
		t.Fatal("blocked words should match whole words")
	}
	cfg.Enabled = false
	if _, ok := DetectAutomod("discord.gg/acorns", 0, 0, false, cfg); ok {
		t.Fatal("disabled automod should not hit")
	}
}

func TestValidateGate(t *testing.T) {
	if err := ValidateGate(true, 24*time.Hour, time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := ValidateGate(true, 24*time.Hour, 24*time.Hour); err == nil {
		t.Fatal("warning must be shorter than the deadline")
	}
	if err := ValidateGate(true, time.Minute, 0); err == nil {
		t.Fatal("deadline is too short")
	}
}

func TestValidateEscalation(t *testing.T) {
	if err := ValidateEscalation(2*time.Hour, 24*time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := ValidateEscalation(48*time.Hour, 24*time.Hour); err == nil {
		t.Fatal("expected the role cap to apply")
	}
	if err := ValidateEscalation(time.Minute, 0); err == nil {
		t.Fatal("expected the minimum duration")
	}
}

func TestTopRolePosition(t *testing.T) {
	positions := map[string]int{"a": 1, "b": 8, "c": 3}
	if got := TopRolePosition(positions, []string{"a", "c"}); got != 3 {
		t.Fatalf("got %d", got)
	}
	if got := TopRolePosition(positions, []string{"b"}); got != 8 {
		t.Fatalf("got %d", got)
	}
}

func TestOutranksRole(t *testing.T) {
	positions := map[string]int{"1568007779296481400": 2, "1568493595244368006": 1, "1579168908060131470": 1, "99": 1}
	if !OutranksRole(positions, []string{"1568493595244368006"}, "1579168908060131470") {
		t.Fatal("an older role at the same position ranks higher")
	}
	if OutranksRole(positions, []string{"1579168908060131470"}, "1568493595244368006") {
		t.Fatal("a newer role at the same position ranks lower")
	}
	if !OutranksRole(positions, []string{"99"}, "1579168908060131470") {
		t.Fatal("a shorter snowflake is older")
	}
	if !OutranksRole(positions, []string{"1579168908060131470", "1568007779296481400"}, "1568493595244368006") {
		t.Fatal("a higher position ranks higher")
	}
	if OutranksRole(positions, []string{"1579168908060131470"}, "1579168908060131470") {
		t.Fatal("a role does not outrank itself")
	}
}

func TestPermissions(t *testing.T) {
	if !CanManageGuild(PermAdministrator) {
		t.Fatal("administrators can manage the server")
	}
	if CanManageGuild(PermKickMembers) {
		t.Fatal("kick alone is not manage server")
	}
	if !HasPermission(PermManageMessages, PermManageMessages) {
		t.Fatal("expected exact permission")
	}
	if !SharesRole([]string{"mod", "member"}, []string{"mod"}) {
		t.Fatal("expected a shared role")
	}
	if SharesRole([]string{"member"}, []string{"mod"}) {
		t.Fatal("member role is not a dashboard role")
	}
}

func TestCanLendTier(t *testing.T) {
	const mod, admin = "mod", "admin"
	cases := []struct {
		name  string
		tier  string
		perms int64
		held  []string
		want  bool
	}{
		{"administrator lends admin", "admin", PermAdministrator, nil, true},
		{"admin role lends admin", "admin", 0, []string{admin}, true},
		{"manage roles cannot lend admin", "admin", PermManageRoles, nil, false},
		{"mod role cannot lend admin", "admin", 0, []string{mod}, false},
		{"manage roles lends mod", "mod", PermManageRoles, nil, true},
		{"mod role lends mod", "mod", 0, []string{mod}, true},
		{"admin role lends mod", "mod", 0, []string{admin}, true},
		{"manage server alone lends nothing", "mod", PermManageGuild, []string{"member"}, false},
	}
	for _, tc := range cases {
		if got := CanLendTier(tc.tier, tc.perms, tc.held, mod, admin); got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
	}
	if CanLendTier("mod", 0, []string{""}, "", "") {
		t.Fatal("unset bot roles match nobody")
	}
}

func TestChannelPermissions(t *testing.T) {
	const send = int64(1 << 11)
	base := PermViewChannel | send
	roles := []string{"role", "other"}
	cases := []struct {
		name       string
		base       int64
		overwrites []Overwrite
		want       int64
	}{
		{"server-wide", base, nil, base},
		{"someone else's overwrite", base, []Overwrite{{ID: "stranger", Deny: base}}, base},
		{"everyone denied, role allowed", base, []Overwrite{{ID: "role", Allow: PermViewChannel}, {ID: "guild", Deny: PermViewChannel}}, base},
		{"one role allows what another denies", base, []Overwrite{{ID: "role", Deny: send}, {ID: "other", Allow: send}}, base},
		{"the member's own overwrite wins", base, []Overwrite{{ID: "me", Deny: send}, {ID: "role", Allow: send}}, PermViewChannel},
		{"nothing works in a hidden channel", base, []Overwrite{{ID: "guild", Deny: PermViewChannel}}, 0},
		{"administrator ignores overwrites", PermAdministrator, []Overwrite{{ID: "me", Deny: base}}, ^int64(0)},
	}
	for _, tc := range cases {
		if got := ChannelPermissions(tc.base, "guild", "me", roles, tc.overwrites); got != tc.want {
			t.Errorf("%s: got %b, want %b", tc.name, got, tc.want)
		}
	}
}

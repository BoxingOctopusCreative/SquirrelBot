//go:build e2e

package e2e_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/BoxingOctopusCreative/SquirrelBot/e2e/harness"
)

// The guest reaches the dashboard through a manager role and holds only Members.
// Nothing they save may hand out, or make the bot trust, a role at or above Members.
func TestDashboardRolesStayBelowTheEditor(t *testing.T) {
	g := newGuild(t)
	guild := "/api/guilds/" + g.ID
	before := ownerBundle(t, g)
	t.Cleanup(func() { restoreBundle(t, g, before) })

	status, body := call(t, http.MethodPut, guild+"/manager-roles", map[string]any{
		"roleIds": []string{g.MemberRoleID},
	}, g.Cookie)
	must(t, status, body, http.StatusOK)

	t.Run("bot mod and admin roles need Manage Server", func(t *testing.T) {
		settings := settingsBody(before)
		settings["adminRoleId"] = g.MemberRoleID
		status, body := call(t, http.MethodPatch, guild, settings, g.GuestCookie)
		must(t, status, body, http.StatusForbidden)

		settings = settingsBody(before)
		settings["modRoleId"] = g.MemberRoleID
		status, body = call(t, http.MethodPatch, guild, settings, g.GuestCookie)
		must(t, status, body, http.StatusForbidden)
	})

	t.Run("autorole above the editor", func(t *testing.T) {
		settings := settingsBody(before)
		settings["autoroleId"] = g.AdminRoleID
		status, body := call(t, http.MethodPatch, guild, settings, g.GuestCookie)
		must(t, status, body, http.StatusForbidden)
	})

	t.Run("unchanged settings still save", func(t *testing.T) {
		// The owner chose roles above the guest. Saving the welcome text must not trip on them.
		settings := settingsBody(before)
		settings["autoroleId"] = g.AdminRoleID
		status, body := call(t, http.MethodPatch, guild, settings, g.Cookie)
		must(t, status, body, http.StatusOK)
		settings["welcomeMessage"] = "Hello again {user}"
		status, body = call(t, http.MethodPatch, guild, settings, g.GuestCookie)
		must(t, status, body, http.StatusOK)
	})

	t.Run("escalation allowlist needs Manage Server", func(t *testing.T) {
		status, body := call(t, http.MethodPut, guild+"/escalation-roles", map[string]any{
			"enabled": true,
			"roles": []any{map[string]any{
				"roleId": g.AdminRoleID, "tier": "admin", "maxDurationSeconds": 86400,
			}},
		}, g.GuestCookie)
		must(t, status, body, http.StatusForbidden)
	})

	t.Run("lending a role follows its tier", func(t *testing.T) {
		status, body := call(t, http.MethodPut, guild+"/escalation-roles", map[string]any{
			"enabled": true,
			"roles": []any{
				map[string]any{"roleId": g.AdminRoleID, "tier": "admin", "maxDurationSeconds": 86400},
				map[string]any{"roleId": g.ModRoleID, "tier": "mod", "maxDurationSeconds": 86400},
			},
		}, g.Cookie)
		must(t, status, body, http.StatusOK)
		for _, roleID := range []string{g.AdminRoleID, g.ModRoleID} {
			status, body = call(t, http.MethodPost, guild+"/escalations", map[string]any{
				"userId": harness.TargetUserID, "roleId": roleID, "duration": "1h", "reason": "Let me in",
			}, g.GuestCookie)
			must(t, status, body, http.StatusForbidden)
		}
	})

	t.Run("custom command roles", func(t *testing.T) {
		status, body := call(t, http.MethodPost, guild+"/commands", map[string]any{
			"name": "gimme", "response": `addRole(args[1])`, "roleIds": []string{g.AdminRoleID},
		}, g.GuestCookie)
		must(t, status, body, http.StatusForbidden)
	})

	t.Run("level rewards", func(t *testing.T) {
		levels := copyMap(t, before["levels"])
		// Earlier tests may already reward one of these roles, and saved roles stay allowed.
		roleID := g.AdminRoleID
		if raw, _ := json.Marshal(levels["rewards"]); strings.Contains(string(raw), roleID) {
			roleID = g.ModRoleID
		}
		levels["rewards"] = []any{map[string]any{"level": 2, "roleId": roleID}}
		status, body := call(t, http.MethodPut, guild+"/levels", levels, g.GuestCookie)
		must(t, status, body, http.StatusForbidden)
	})

	t.Run("application roles", func(t *testing.T) {
		gate := copyMap(t, before["gate"])
		gate["assignRoleIds"] = []string{g.AdminRoleID}
		gate["unassignRoleIds"] = []string{}
		status, body := call(t, http.MethodPut, guild+"/gate", gate, g.GuestCookie)
		must(t, status, body, http.StatusForbidden)
	})
}

func ownerBundle(t *testing.T, g *harness.Guild) map[string]any {
	t.Helper()
	status, body := call(t, http.MethodGet, "/api/guilds/"+g.ID, nil, g.Cookie)
	must(t, status, body, http.StatusOK)
	return asMap(t, body)
}

func settingsBody(bundle map[string]any) map[string]any {
	g := bundle["guild"].(map[string]any)
	out := map[string]any{}
	for _, key := range []string{
		"modLogChannelId", "modRoleId", "adminRoleId", "welcomeChannelId", "welcomeMessage",
		"leaveChannelId", "leaveMessage", "autoroleId", "prefix", "welcomeEnabled",
	} {
		out[key] = g[key]
	}
	return out
}

func copyMap(t *testing.T, value any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// restoreBundle puts back what the test changed, as the owner.
func restoreBundle(t *testing.T, g *harness.Guild, before map[string]any) {
	t.Helper()
	guild := "/api/guilds/" + g.ID
	status, body := call(t, http.MethodPatch, guild, settingsBody(before), g.Cookie)
	if status != http.StatusOK {
		t.Errorf("restore settings %d %s", status, body)
	}
	roles := before["escalationRoles"]
	if roles == nil {
		roles = []any{}
	}
	enabled := before["guild"].(map[string]any)["firecallEnabled"]
	status, body = call(t, http.MethodPut, guild+"/escalation-roles", map[string]any{
		"enabled": enabled, "roles": roles,
	}, g.Cookie)
	if status != http.StatusOK {
		t.Errorf("restore escalation roles %d %s", status, body)
	}
	managers := before["managerRoleIds"]
	if managers == nil {
		managers = []any{}
	}
	status, body = call(t, http.MethodPut, guild+"/manager-roles", map[string]any{"roleIds": managers}, g.Cookie)
	if status != http.StatusOK {
		t.Errorf("restore manager roles %d %s", status, body)
	}
	status, _ = call(t, http.MethodDelete, guild+"/commands/gimme", nil, g.Cookie)
	if status != http.StatusNoContent && status != http.StatusNotFound {
		t.Errorf("delete gimme %d", status)
	}
}

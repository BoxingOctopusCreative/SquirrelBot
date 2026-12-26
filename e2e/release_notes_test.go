//go:build e2e

package e2e_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/e2e/harness"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
)

type releaseList struct {
	items []domain.Release
	err   error
}

func (r *releaseList) Recent(context.Context) ([]domain.Release, error) { return r.items, r.err }

func (r *releaseList) publish(tag string, at time.Time) {
	r.items = append([]domain.Release{{
		Tag: tag, URL: "https://example.com/" + tag, PublishedAt: at,
		Body: "Container image: x\n\nChanges:\n\n- Change in " + tag + " (#7)\n",
	}}, r.items...)
}

func releaseFeed(t *testing.T) *releaseList {
	t.Helper()
	feed := &releaseList{}
	stack.Bot.SetReleaseFeed(feed)
	t.Cleanup(func() { stack.Bot.SetReleaseFeed(nil) })
	return feed
}

func saveReleaseNotes(t *testing.T, g *harness.Guild, enabled bool, channelID, roleID string) {
	t.Helper()
	status, body := call(t, http.MethodPut, "/api/guilds/"+g.ID+"/release-notes",
		map[string]any{"enabled": enabled, "channelId": channelID, "roleId": roleID}, g.Cookie)
	must(t, status, body, http.StatusOK)
}

// releasePosts runs one check and returns the content of everything in the channel.
func releasePosts(t *testing.T, channelID string) []string {
	t.Helper()
	stack.Bot.PostReleaseNotes(t.Context())
	out := []string{}
	for _, message := range stack.Discord.Messages(channelID) {
		out = append(out, message.Content)
	}
	return out
}

func wantPosts(t *testing.T, step string, got []string, want ...string) {
	t.Helper()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("%s: posted %q, want %q", step, got, want)
	}
}

func releaseText(tag string) string {
	return "SquirrelBot " + tag + "\n- Change in " + tag + " ([#7](https://github.com/" + domain.Repository + "/pull/7))"
}

func TestReleaseNotes(t *testing.T) {
	g := newGuild(t)
	feed := releaseFeed(t)
	channel := g.AnnounceChannelID
	soon := func(n int) time.Time { return time.Now().Add(time.Duration(n) * time.Second).Truncate(time.Second) }

	feed.publish("v1.0.0", time.Now().Add(-time.Hour))
	wantPosts(t, "never set up", releasePosts(t, channel))
	saveReleaseNotes(t, g, true, channel, "")
	wantPosts(t, "a release from before it was on", releasePosts(t, channel))

	feed.publish("v1.1.0", soon(1))
	wantPosts(t, "a new release", releasePosts(t, channel), releaseText("v1.1.0"))
	wantPosts(t, "the same release again", releasePosts(t, channel), releaseText("v1.1.0"))
	if message := stack.Discord.Messages(channel)[0]; len(message.MentionRoles) != 0 {
		t.Fatalf("no role was chosen: %+v", message)
	}

	// With a role the message is the ping, and the notes are in the embed.
	saveReleaseNotes(t, g, true, channel, g.MemberRoleID)
	ping := "<@&" + g.MemberRoleID + ">"
	feed.publish("v1.2.0", soon(2))
	wantPosts(t, "with a role", releasePosts(t, channel), releaseText("v1.1.0"), ping)
	for _, message := range stack.Discord.Messages(channel) {
		if message.Content == ping && !slices.Equal(message.MentionRoles, []string{g.MemberRoleID}) {
			t.Fatalf("the role is not allowed to be pinged: %+v", message)
		}
	}

	feed.err = errors.New("github is down")
	feed.publish("v1.3.0", soon(3))
	wantPosts(t, "while GitHub is down", releasePosts(t, channel), releaseText("v1.1.0"), ping)
	feed.err = nil
	feed.publish("v1.4.0", soon(4))
	wantPosts(t, "both missed releases", releasePosts(t, channel), releaseText("v1.1.0"), ping, ping, ping)

	saveReleaseNotes(t, g, false, channel, "")
	feed.publish("v1.5.0", soon(5))
	wantPosts(t, "while off", releasePosts(t, channel), releaseText("v1.1.0"), ping, ping, ping)
}

func TestReleaseNotesRetry(t *testing.T) {
	g, other := newGuild(t), newGuild(t)
	feed := releaseFeed(t)
	broken := stack.Discord.AddChannel(g.ID, "", "no-entry", 0)
	stack.Discord.ForbidChannel(broken)
	saveReleaseNotes(t, g, true, broken, "")
	saveReleaseNotes(t, other, true, other.AnnounceChannelID, "")
	feed.publish("v2.0.0", time.Now().Add(time.Second).Truncate(time.Second))
	wantPosts(t, "another server's broken channel", releasePosts(t, other.AnnounceChannelID), releaseText("v2.0.0"))

	saveReleaseNotes(t, g, true, g.AnnounceChannelID, "")
	wantPosts(t, "once the channel is fixed", releasePosts(t, g.AnnounceChannelID), releaseText("v2.0.0"))
	wantPosts(t, "the other server only once", releasePosts(t, other.AnnounceChannelID), releaseText("v2.0.0"))
}

func TestReleaseNotesSettings(t *testing.T) {
	g := newGuild(t)
	path := "/api/guilds/" + g.ID + "/release-notes"
	for name, body := range map[string]map[string]any{
		"channel":   {"enabled": true, "channelId": "general"},
		"role":      {"enabled": true, "roleId": "mods"},
		"@everyone": {"enabled": true, "roleId": g.ID},
	} {
		if status, _ := call(t, http.MethodPut, path, body, g.Cookie); status != http.StatusBadRequest {
			t.Errorf("%s: status %d", name, status)
		}
	}
	status, body := call(t, http.MethodPut, path, map[string]any{"enabled": true}, g.GuestCookie)
	must(t, status, body, http.StatusForbidden)
}

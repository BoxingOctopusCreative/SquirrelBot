package domain

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestReleaseNotes(t *testing.T) {
	link := "([#106](https://github.com/BoxingOctopusCreative/SquirrelBot/pull/106))"
	for name, tc := range map[string]struct{ body, want string }{
		"only the changes":    {"Helm chart:\n\n```sh\nhelm\n```\n\nChanges:\n\n- Clean up phones (#106)\n\n", "- Clean up phones " + link},
		"windows line ends":   {"Image\r\n\r\nChanges:\r\n\r\n- One\r\n- Two", "- One\n- Two"},
		"written by hand":     {"Big news.\n\nNew things.", "Big news.\n\nNew things."},
		"starts with changes": {"Changes:\n- One", "- One"},
		"no changes listed":   {"Image\n\nChanges:\n\n", "Image\n\nChanges:"},
		"empty":               {" \n", "This release has no notes."},
	} {
		if got := ReleaseNotes(tc.body); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}

	long := ReleaseNotes("Changes:\n" + strings.Repeat("- A change with a link (#12)\n", 200))
	if utf8.RuneCountInString(long) > 4096 || !strings.HasSuffix(long, "/pull/12))\n…") {
		t.Errorf("long notes end %q", long[len(long)-40:])
	}
	if got := ReleaseNotes(strings.Repeat("🐿", 5000)); utf8.RuneCountInString(got) > 4096 || !utf8.ValidString(got) {
		t.Errorf("one long line is %d characters", utf8.RuneCountInString(got))
	}
}

func TestDueReleases(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	ago := func(tag string, age time.Duration) Release { return Release{Tag: tag, PublishedAt: now.Add(-age)} }
	all := []Release{ago("new", time.Hour), ago("middle", 2*time.Hour), ago("posted", 3*time.Hour), ago("stale", 30*time.Hour)}
	tags := func(after time.Duration) string {
		var out []string
		for _, release := range DueReleases(all, now.Add(-after), now) {
			out = append(out, release.Tag)
		}
		return strings.Join(out, " ")
	}
	if got := tags(3 * time.Hour); got != "middle new" {
		t.Errorf("after the posted one: %q", got)
	}
	if got := tags(90 * time.Hour); got != "posted middle new" {
		t.Errorf("after a long gap: %q", got)
	}
	if got := tags(0); got != "" {
		t.Errorf("up to date: %q", got)
	}
}

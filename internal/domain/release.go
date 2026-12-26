package domain

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Repository is where SquirrelBot's releases are published.
const Repository = "BoxingOctopusCreative/SquirrelBot"

const (
	// MaxReleaseAge is how late a release can still be posted. A server whose channel was
	// broken for a week should not get a week of pings once it is fixed.
	MaxReleaseAge = 24 * time.Hour
	// maxReleaseNotes leaves room below Discord's 4,096 character limit.
	maxReleaseNotes = 3500
)

var pullRequestRef = regexp.MustCompile(`\(#(\d+)\)`)

// Release is one published version of the bot.
type Release struct {
	Tag         string
	URL         string
	Body        string
	PublishedAt time.Time
}

// DueReleases returns the releases published after a time that are still recent, oldest first.
func DueReleases(all []Release, after, now time.Time) []Release {
	var due []Release
	for _, release := range all {
		if release.PublishedAt.After(after) && now.Sub(release.PublishedAt) < MaxReleaseAge {
			due = append(due, release)
		}
	}
	slices.SortFunc(due, func(a, b Release) int { return a.PublishedAt.Compare(b.PublishedAt) })
	return due
}

// ReleaseNotes is the part of a release's text worth showing server members. The release
// workflow writes install steps, then a Changes: line and the list of changes.
func ReleaseNotes(body string) string {
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if _, changes, ok := strings.Cut("\n"+body, "\nChanges:\n"); ok && strings.TrimSpace(changes) != "" {
		body = strings.TrimSpace(changes)
	}
	if body == "" {
		return "This release has no notes."
	}
	body = pullRequestRef.ReplaceAllString(body, "([#$1](https://github.com/"+Repository+"/pull/$1))")
	if utf8.RuneCountInString(body) <= maxReleaseNotes {
		return body
	}
	short := string([]rune(body)[:maxReleaseNotes])
	// Stop at a whole line, so a link is not cut in half.
	if end := strings.LastIndexByte(short, '\n'); end > 0 {
		short = short[:end]
	}
	return strings.TrimSpace(short) + "\n…"
}

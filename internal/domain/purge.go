package domain

import (
	"errors"
	"strings"
	"time"
)

const (
	PurgeMinMinutes = 1
	PurgeMaxMinutes = 43200
	// PurgeMaxAge stays inside Discord's 14 day bulk-delete limit.
	// Manual /purge uses this same window.
	PurgeMaxAge = 13 * 24 * time.Hour
)

// Discord channel types the dashboard already lists.
const (
	purgeGuildText = 0
	purgeGuildNews = 5
)

var purgePresets = []struct {
	Key     string
	Seconds int
}{
	{"1h", 3600},
	{"4h", 4 * 3600},
	{"12h", 12 * 3600},
	{"24h", 24 * 3600},
	{"7d", 7 * 24 * 3600},
}

// PurgeInterval is one saved length. An empty Preset with a Cron is a custom schedule.
type PurgeInterval struct {
	Preset  string
	Cron    string
	Seconds int
}

// TooOldToBulkDelete reports whether Discord would reject this message in a bulk delete.
func TooOldToBulkDelete(sent, now time.Time) bool {
	return sent.Before(now.Add(-PurgeMaxAge))
}

// PurgeChannelAllowed is true for a guild text channel or an announcement channel.
func PurgeChannelAllowed(channelType int) bool {
	return channelType == purgeGuildText || channelType == purgeGuildNews
}

// ParsePurgeInterval accepts either a preset key or a five-field cron schedule, not both.
func ParsePurgeInterval(preset, cron string) (PurgeInterval, error) {
	preset = strings.TrimSpace(preset)
	cron = strings.Join(strings.Fields(cron), " ")
	if preset != "" && cron != "" {
		return PurgeInterval{}, errors.New("Choose a common interval or a custom schedule.")
	}
	if preset == "" && cron == "" {
		return PurgeInterval{}, errors.New("Choose a common interval or a custom schedule.")
	}
	if preset != "" {
		for _, item := range purgePresets {
			if item.Key == preset {
				return PurgeInterval{Preset: item.Key, Seconds: item.Seconds}, nil
			}
		}
		return PurgeInterval{}, errors.New("Choose a common interval or a custom schedule.")
	}
	spec, err := parseCron(cron)
	if err != nil {
		return PurgeInterval{}, err
	}
	minGap, _, err := spec.gaps()
	if err != nil {
		return PurgeInterval{}, err
	}
	seconds := int(minGap / time.Second)
	if seconds < PurgeMinMinutes*60 || seconds > PurgeMaxMinutes*60 {
		return PurgeInterval{}, errCronRange
	}
	return PurgeInterval{Cron: cron, Seconds: seconds}, nil
}

// NextPurgeRun is the next time a saved schedule should wipe.
// A cron schedule uses UTC. A preset uses its fixed length.
func NextPurgeRun(preset, cron string, seconds int, from time.Time) time.Time {
	if strings.TrimSpace(cron) != "" {
		if spec, err := parseCron(cron); err == nil {
			if next, ok := spec.next(from); ok {
				return next
			}
		}
	}
	if seconds < PurgeMinMinutes*60 {
		seconds = PurgeMinMinutes * 60
	}
	return from.UTC().Add(time.Duration(seconds) * time.Second)
}

// UpcomingPurgeRuns lists n wipes starting at first. A preset counts from when the
// last wipe finished, so its later times can land a few seconds after the listed ones.
func UpcomingPurgeRuns(preset, cron string, seconds int, first time.Time, n int) []time.Time {
	out := make([]time.Time, 0, n)
	for at := first.UTC(); len(out) < n; at = NextPurgeRun(preset, cron, seconds, at) {
		out = append(out, at)
	}
	return out
}

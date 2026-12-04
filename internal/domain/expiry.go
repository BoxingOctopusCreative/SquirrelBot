package domain

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

const discordEpochMs = 1420070400000

var expiryPresets = []struct {
	Key     string
	Seconds int
}{
	{"15m", 15 * 60},
	{"1h", 3600},
	{"4h", 4 * 3600},
	{"24h", 24 * 3600},
	{"7d", 7 * 24 * 3600},
}

// ParseExpiryPreset returns the message lifetime for a preset key.
func ParseExpiryPreset(preset string) (int, error) {
	preset = strings.TrimSpace(preset)
	for _, item := range expiryPresets {
		if item.Key == preset {
			return item.Seconds, nil
		}
	}
	return 0, errors.New("Choose how long messages last.")
}

// SnowflakeAt is the lowest id Discord can give a message posted at t.
// A before= query with it returns only messages posted earlier than t.
func SnowflakeAt(t time.Time) string {
	ms := t.UnixMilli() - discordEpochMs
	if ms < 0 {
		ms = 0
	}
	return strconv.FormatUint(uint64(ms)<<22, 10)
}

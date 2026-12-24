package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	ThreadArchive = "archive"
	ThreadClose   = "close"
	ThreadDelete  = "delete"
)

const (
	MinThreadIdle = time.Hour
	MaxThreadIdle = 365 * 24 * time.Hour
	// ThreadDeleteGrace holds back the first sweep of a delete rule, so a mistake can be undone.
	ThreadDeleteGrace = 10 * time.Minute
)

// ParseThreadAction checks what a cleanup rule does to an idle thread.
func ParseThreadAction(raw string) (string, error) {
	switch action := strings.ToLower(strings.TrimSpace(raw)); action {
	case ThreadArchive, ThreadClose, ThreadDelete:
		return action, nil
	}
	return "", errors.New("Choose archive, close, or delete.")
}

// ParseThreadIdle reads how long a thread must be quiet, such as 36h, 7d, or 2w.
func ParseThreadIdle(raw string) (time.Duration, error) {
	idle, err := ParseDuration(raw)
	if err != nil {
		return 0, errors.New("Write the idle time like 36h, 7d, or 2w.")
	}
	if idle < MinThreadIdle || idle > MaxThreadIdle {
		return 0, errors.New("Choose an idle time from 1 hour to 365 days.")
	}
	return idle, nil
}

// ThreadIdleLabel writes an idle time in whole days when it can, such as "30 days".
func ThreadIdleLabel(idle time.Duration) string {
	unit, n := "", time.Duration(0)
	switch {
	case idle%(24*time.Hour) == 0:
		unit, n = "day", idle/(24*time.Hour)
	case idle%time.Hour == 0:
		unit, n = "hour", idle/time.Hour
	default:
		return FormatDuration(idle)
	}
	if n != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s", n, unit)
}

// ThreadParentAllowed is true for the channel types that hold threads or posts:
// text, announcement, forum, and media.
func ThreadParentAllowed(channelType int) bool {
	switch channelType {
	case 0, 5, 15, 16:
		return true
	}
	return false
}

// SnowflakeTime is when Discord created an id. It is the zero time when id is not one.
func SnowflakeTime(id string) time.Time {
	n, err := strconv.ParseUint(id, 10, 64)
	if err != nil || n == 0 {
		return time.Time{}
	}
	return time.UnixMilli(int64(n>>22) + discordEpochMs).UTC()
}

// ThreadLastActive is when a thread last had activity: its newest message, or its creation
// when it has none. Reopening an open thread counts too, so one a moderator just reopened
// is not swept straight away. Archiving does not count as activity.
func ThreadLastActive(threadID, lastMessageID string, archived bool, archiveChanged time.Time) time.Time {
	last := SnowflakeTime(threadID)
	if at := SnowflakeTime(lastMessageID); at.After(last) {
		last = at
	}
	if !archived && archiveChanged.After(last) {
		last = archiveChanged.UTC()
	}
	return last
}

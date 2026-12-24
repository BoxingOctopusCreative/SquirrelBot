package domain

import (
	"testing"
	"time"
)

func TestParseThreadIdle(t *testing.T) {
	for raw, want := range map[string]time.Duration{"1h": time.Hour, "7d": 7 * 24 * time.Hour, "2w": 14 * 24 * time.Hour, "365d": MaxThreadIdle} {
		if got, err := ParseThreadIdle(raw); err != nil || got != want {
			t.Errorf("%q: %v %v", raw, got, err)
		}
	}
	for _, raw := range []string{"", "soon", "59m", "366d", "0d"} {
		if got, err := ParseThreadIdle(raw); err == nil {
			t.Errorf("%q was accepted as %v", raw, got)
		}
	}
}

func TestParseThreadAction(t *testing.T) {
	if got, err := ParseThreadAction(" Close "); err != nil || got != ThreadClose {
		t.Fatalf("close: %q %v", got, err)
	}
	if _, err := ParseThreadAction("lock"); err == nil {
		t.Fatal("an unknown action was accepted")
	}
}

func TestThreadIdleLabel(t *testing.T) {
	for idle, want := range map[time.Duration]string{
		time.Hour: "1 hour", 36 * time.Hour: "36 hours", 24 * time.Hour: "1 day", 30 * 24 * time.Hour: "30 days", 90 * time.Minute: "1h30m",
	} {
		if got := ThreadIdleLabel(idle); got != want {
			t.Errorf("%v: %q, want %q", idle, got, want)
		}
	}
}

func TestThreadLastActive(t *testing.T) {
	made := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	posted := made.Add(48 * time.Hour)
	changed := made.Add(96 * time.Hour)
	id, message := SnowflakeAt(made), SnowflakeAt(posted)
	if got := ThreadLastActive(id, "", false, time.Time{}); !got.Equal(made) {
		t.Errorf("no messages: %v", got)
	}
	if got := ThreadLastActive(id, message, false, made); !got.Equal(posted) {
		t.Errorf("newest message: %v", got)
	}
	if got := ThreadLastActive(id, message, false, changed); !got.Equal(changed) {
		t.Errorf("reopened: %v", got)
	}
	if got := ThreadLastActive(id, message, true, changed); !got.Equal(posted) {
		t.Errorf("archived: %v", got)
	}
}

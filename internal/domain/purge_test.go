package domain

import (
	"testing"
	"time"
)

func TestParsePurgeInterval(t *testing.T) {
	hour, err := ParsePurgeInterval("1h", "")
	if err != nil || hour.Preset != "1h" || hour.Cron != "" || hour.Seconds != 3600 {
		t.Fatalf("1h: %+v %v", hour, err)
	}
	for _, key := range []string{"4h", "12h", "24h", "7d"} {
		got, err := ParsePurgeInterval(key, "")
		if err != nil || got.Preset != key || got.Seconds <= 0 {
			t.Fatalf("%s: %+v %v", key, got, err)
		}
	}
	everyMinute, err := ParsePurgeInterval("", "* * * * *")
	if err != nil || everyMinute.Preset != "" || everyMinute.Cron != "* * * * *" || everyMinute.Seconds != 60 {
		t.Fatalf("every minute: %+v %v", everyMinute, err)
	}
	hourly, err := ParsePurgeInterval("", "0 * * * *")
	if err != nil || hourly.Preset != "" || hourly.Seconds != 3600 {
		t.Fatalf("hourly cron stays custom: %+v %v", hourly, err)
	}
	weekdays, err := ParsePurgeInterval("", "0 9 * * MON-FRI")
	if err != nil || weekdays.Preset != "" || weekdays.Cron != "0 9 * * MON-FRI" || weekdays.Seconds != 24*3600 {
		t.Fatalf("weekdays: %+v %v", weekdays, err)
	}
	if _, err := ParsePurgeInterval("1h", "0 * * * *"); err == nil {
		t.Fatal("preset and cron together should fail")
	}
	if _, err := ParsePurgeInterval("", ""); err == nil {
		t.Fatal("empty interval should fail")
	}
	if _, err := ParsePurgeInterval("2h", ""); err == nil {
		t.Fatal("unknown preset should fail")
	}
	if _, err := ParsePurgeInterval("", "* * * * * *"); err == nil {
		t.Fatal("six fields should fail")
	}
	if _, err := ParsePurgeInterval("", "0 0 31 2 *"); err == nil {
		t.Fatal("a day that never happens should fail")
	}
	if _, err := ParsePurgeInterval("", "0 0 1 1 *"); err == nil {
		t.Fatal("once a year should fail")
	}
}

func TestNextPurgeRun(t *testing.T) {
	from := time.Date(2026, 11, 27, 18, 30, 0, 0, time.UTC)
	if got := NextPurgeRun("", "* * * * *", 60, from); !got.Equal(from.Add(time.Minute)) {
		t.Fatalf("next minute: %s", got)
	}
	if got := NextPurgeRun("", "0 * * * *", 3600, from); !got.Equal(time.Date(2026, 11, 27, 19, 0, 0, 0, time.UTC)) {
		t.Fatalf("next hour: %s", got)
	}
	monday := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	if got := NextPurgeRun("", "0 9 * * 1-5", 86400, from); !got.Equal(monday) {
		t.Fatalf("next weekday: %s", got)
	}
	if got := NextPurgeRun("1h", "", 3600, from); !got.Equal(from.Add(time.Hour)) {
		t.Fatalf("preset: %s", got)
	}
}

func TestUpcomingPurgeRuns(t *testing.T) {
	saved := time.Date(2026, 12, 4, 3, 40, 0, 0, time.UTC)
	first := NextPurgeRun("", "*/15 * * * *", 900, saved)
	got := UpcomingPurgeRuns("", "*/15 * * * *", 900, first, 3)
	want := []time.Time{
		time.Date(2026, 12, 4, 3, 45, 0, 0, time.UTC),
		time.Date(2026, 12, 4, 4, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 4, 4, 15, 0, 0, time.UTC),
	}
	if len(got) != len(want) {
		t.Fatalf("cron runs: %v", got)
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Fatalf("cron run %d: %s, want %s", i, got[i], want[i])
		}
	}
	daily := UpcomingPurgeRuns("24h", "", 86400, saved, 2)
	if len(daily) != 2 || !daily[0].Equal(saved) || !daily[1].Equal(saved.Add(24*time.Hour)) {
		t.Fatalf("preset runs: %v", daily)
	}
}

func TestTooOldToBulkDelete(t *testing.T) {
	now := time.Date(2026, 11, 27, 18, 0, 0, 0, time.UTC)
	if TooOldToBulkDelete(now.Add(-12*24*time.Hour), now) {
		t.Fatal("12 days is still deletable")
	}
	if TooOldToBulkDelete(now.Add(-PurgeMaxAge), now) {
		t.Fatal("the cutoff instant matches manual purge and is still deletable")
	}
	if !TooOldToBulkDelete(now.Add(-PurgeMaxAge-time.Second), now) {
		t.Fatal("past the shared cutoff should be skipped")
	}
	if !TooOldToBulkDelete(now.Add(-15*24*time.Hour), now) {
		t.Fatal("15 days should be skipped")
	}
}

func TestPurgeChannelAllowed(t *testing.T) {
	if !PurgeChannelAllowed(0) || !PurgeChannelAllowed(5) {
		t.Fatal("text and announcement channels can be scheduled")
	}
	for _, kind := range []int{2, 4, 15, 16} {
		if PurgeChannelAllowed(kind) {
			t.Fatalf("channel type %d should be rejected", kind)
		}
	}
}

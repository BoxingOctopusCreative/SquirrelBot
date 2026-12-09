package domain

import (
	"testing"
	"time"
)

func TestParseExpiryPreset(t *testing.T) {
	for key, want := range map[string]int{"15m": 900, "1h": 3600, "4h": 14400, "24h": 86400, "7d": 604800} {
		got, err := ParseExpiryPreset(key)
		if err != nil || got != want {
			t.Fatalf("%s: %d %v", key, got, err)
		}
	}
	for _, key := range []string{"", "12h", "30d", "*/15 * * * *"} {
		if _, err := ParseExpiryPreset(key); err == nil {
			t.Fatalf("%q should fail", key)
		}
	}
}

func TestSnowflakeAt(t *testing.T) {
	// Discord's documented example: 175928847299117063 was created 2016-04-30 11:18:25.796 UTC.
	at := time.Date(2016, 4, 30, 11, 18, 25, 796*int(time.Millisecond), time.UTC)
	if got := SnowflakeAt(at); got != "175928847298985984" {
		t.Fatalf("snowflake %s", got)
	}
	if got := SnowflakeAt(time.Unix(0, 0)); got != "0" {
		t.Fatalf("before the Discord epoch %s", got)
	}
}

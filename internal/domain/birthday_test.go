package domain

import (
	"testing"
	"time"
)

func TestValidateBirthday(t *testing.T) {
	now := time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)
	y1995 := 1995
	y2000 := 2000
	y2001 := 2001
	y2027 := 2027
	y2026 := 2026
	y1899 := 1899

	cases := []struct {
		name    string
		month   int
		day     int
		year    *int
		wantErr bool
	}{
		{"valid month day", 3, 15, nil, false},
		{"valid feb 29 no year", 2, 29, nil, false},
		{"valid feb 29 leap year", 2, 29, &y2000, false},
		{"invalid feb 29 non leap year", 2, 29, &y2001, true},
		{"invalid month 0", 0, 10, nil, true},
		{"invalid month 13", 13, 10, nil, true},
		{"invalid april 31", 4, 31, nil, true},
		{"valid with year", 7, 4, &y1995, false},
		{"year too old", 7, 4, &y1899, true},
		{"year in future", 1, 1, &y2027, true},
		{"date in future same year", 12, 25, &y2026, true},
		{"today is valid", 12, 9, &y2026, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateBirthday(tc.month, tc.day, tc.year, now)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateBirthday(%d,%d,%v) err=%v wantErr=%v", tc.month, tc.day, tc.year, err, tc.wantErr)
			}
		})
	}
}

func TestValidateTimezone(t *testing.T) {
	tz, err := ValidateTimezone("")
	if err != nil || tz != "UTC" {
		t.Fatalf("empty tz = %q, %v", tz, err)
	}
	tz, err = ValidateTimezone("America/New_York")
	if err != nil || tz != "America/New_York" {
		t.Fatalf("valid tz = %q, %v", tz, err)
	}
	if _, err := ValidateTimezone("Not/A_Zone"); err == nil {
		t.Fatal("expected error for invalid timezone")
	}
}

func TestRenderBirthdayMessage(t *testing.T) {
	y := 2000
	if got := RenderBirthdayMessage("", "123", "Ryan", nil, 2026); got != "Happy birthday, <@123>!" {
		t.Fatalf("got %q", got)
	}
	if got := RenderBirthdayMessage("", "123", "Ryan", &y, 2026); got != "Happy birthday, <@123>! Turning 26 today!" {
		t.Fatalf("got %q", got)
	}
	if got := RenderBirthdayMessage("Cake for {user} ({username}), age {age}!", "123", "Ryan", &y, 2026); got != "Cake for <@123> (Ryan), age 26!" {
		t.Fatalf("got %q", got)
	}
}

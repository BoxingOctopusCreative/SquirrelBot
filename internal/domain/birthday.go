package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	MaxBirthdayMessage = 1000
	MinBirthYear       = 1900
)

func IsLeapYear(year int) bool {
	return (year%4 == 0 && year%100 != 0) || year%400 == 0
}

func DaysInMonth(month, year int) int {
	switch month {
	case 1, 3, 5, 7, 8, 10, 12:
		return 31
	case 4, 6, 9, 11:
		return 30
	case 2:
		if IsLeapYear(year) {
			return 29
		}
		return 28
	default:
		return 0
	}
}

func ValidateBirthday(month, day int, year *int, now time.Time) error {
	if month < 1 || month > 12 {
		return errors.New("Month must be between 1 and 12.")
	}
	checkYear := 2000 // Leap year so Feb 29 is valid when year is omitted.
	if year != nil {
		if *year < MinBirthYear || *year > now.Year() {
			return fmt.Errorf("Year must be between %d and %d.", MinBirthYear, now.Year())
		}
		checkYear = *year
	}
	maxDay := DaysInMonth(month, checkYear)
	if day < 1 || day > maxDay {
		return fmt.Errorf("%s only has %d days.", time.Month(month).String(), maxDay)
	}
	if year != nil {
		bday := time.Date(*year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		if bday.After(today) {
			return errors.New("Birthday cannot be in the future.")
		}
	}
	return nil
}

func ValidateTimezone(tz string) (string, error) {
	tz = strings.TrimSpace(tz)
	if tz == "" {
		return "UTC", nil
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return "", fmt.Errorf("Unknown timezone %q.", tz)
	}
	return tz, nil
}

func FormatBirthday(month, day int, year *int) string {
	name := time.Month(month).String()
	if year != nil && *year > 0 {
		return fmt.Sprintf("%s %d, %d", name, day, *year)
	}
	return fmt.Sprintf("%s %d", name, day)
}

func RenderBirthdayMessage(template, userID, userName string, birthYear *int, currentYear int) string {
	mention := fmt.Sprintf("<@%s>", userID)
	age := 0
	if birthYear != nil && *birthYear > 0 && currentYear > *birthYear {
		age = currentYear - *birthYear
	}
	template = strings.TrimSpace(template)
	if template == "" {
		if age > 0 {
			return fmt.Sprintf("Happy birthday, %s! Turning %d today!", mention, age)
		}
		return fmt.Sprintf("Happy birthday, %s!", mention)
	}
	ageText := ""
	if age > 0 {
		ageText = fmt.Sprintf("%d", age)
	}
	r := strings.NewReplacer(
		"{user}", mention,
		"{username}", userName,
		"{age}", ageText,
	)
	return strings.TrimSpace(r.Replace(template))
}

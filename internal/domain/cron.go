package domain

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

const purgeCronLimit = 256

var (
	errCronFields = errors.New("Use five cron fields: minute, hour, day of month, month, day of week. The shortest schedule is once a minute.")
	errCronValue  = errors.New("That cron schedule is not valid.")
	errCronNever  = errors.New("That schedule never runs.")
	errCronRange  = errors.New("The shortest schedule is once a minute, and a custom schedule has to run at least once every 30 days.")
)

var cronMonths = map[string]int{
	"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4, "MAY": 5, "JUN": 6,
	"JUL": 7, "AUG": 8, "SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12,
}

var cronWeekdays = map[string]int{
	"SUN": 0, "MON": 1, "TUE": 2, "WED": 3, "THU": 4, "FRI": 5, "SAT": 6,
}

// cronSpec is a five-field schedule. A bare * on the day fields is unrestricted.
// When both day fields are restricted, a time matches if either one matches.
type cronSpec struct {
	minute [60]bool
	hour   [24]bool
	dom    [32]bool
	month  [13]bool
	dow    [7]bool
	domAny bool
	dowAny bool
}

func parseCron(expr string) (cronSpec, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" || len(expr) > purgeCronLimit {
		return cronSpec{}, errCronFields
	}
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return cronSpec{}, errCronFields
	}
	minute, _, err := parseCronField(fields[0], 0, 59, nil, false)
	if err != nil {
		return cronSpec{}, err
	}
	hour, _, err := parseCronField(fields[1], 0, 23, nil, false)
	if err != nil {
		return cronSpec{}, err
	}
	dom, domAny, err := parseCronField(fields[2], 1, 31, nil, false)
	if err != nil {
		return cronSpec{}, err
	}
	month, _, err := parseCronField(fields[3], 1, 12, cronMonths, false)
	if err != nil {
		return cronSpec{}, err
	}
	dow, dowAny, err := parseCronField(fields[4], 0, 6, cronWeekdays, true)
	if err != nil {
		return cronSpec{}, err
	}
	var spec cronSpec
	copy(spec.minute[:], minute)
	copy(spec.hour[:], hour)
	copy(spec.dom[:], dom)
	copy(spec.month[:], month)
	copy(spec.dow[:], dow)
	spec.domAny = domAny
	spec.dowAny = dowAny
	return spec, nil
}

func parseCronField(raw string, min, max int, names map[string]int, weekday bool) ([]bool, bool, error) {
	limit := max
	if weekday {
		limit = 7
	}
	size := max + 1
	bits := make([]bool, size)
	if raw == "*" {
		for n := min; n <= max; n++ {
			bits[n] = true
		}
		return bits, true, nil
	}
	for _, part := range strings.Split(raw, ",") {
		if part == "" {
			return nil, false, errCronValue
		}
		base := part
		step := 1
		if left, right, ok := strings.Cut(part, "/"); ok {
			if right == "" || strings.Contains(right, "/") || strings.Contains(left, "/") {
				return nil, false, errCronValue
			}
			parsed, err := strconv.Atoi(right)
			if err != nil || parsed < 1 {
				return nil, false, errCronValue
			}
			base = left
			step = parsed
		}
		start, end, err := cronRange(base, min, max, limit, names, weekday)
		if err != nil {
			return nil, false, err
		}
		if !strings.Contains(part, "/") && !strings.Contains(base, "-") && base != "*" {
			end = start
		}
		if start > end {
			return nil, false, errCronValue
		}
		hit := false
		for n := start; n <= end; n += step {
			hit = true
			if weekday && n == 7 {
				bits[0] = true
				continue
			}
			if n < min || n > max {
				return nil, false, errCronValue
			}
			bits[n] = true
		}
		if !hit {
			return nil, false, errCronValue
		}
	}
	return bits, false, nil
}

func cronRange(base string, min, max, limit int, names map[string]int, weekday bool) (int, int, error) {
	if base == "*" || base == "" {
		if base == "" {
			return 0, 0, errCronValue
		}
		return min, max, nil
	}
	if left, right, ok := strings.Cut(base, "-"); ok {
		if left == "" || right == "" || strings.Contains(right, "-") {
			return 0, 0, errCronValue
		}
		start, err := cronBound(left, min, limit, names, weekday)
		if err != nil {
			return 0, 0, err
		}
		end, err := cronBound(right, min, limit, names, weekday)
		if err != nil {
			return 0, 0, err
		}
		return start, end, nil
	}
	n, err := cronBound(base, min, limit, names, weekday)
	if err != nil {
		return 0, 0, err
	}
	return n, max, nil
}

func cronBound(raw string, min, limit int, names map[string]int, weekday bool) (int, error) {
	if names != nil {
		if n, ok := names[strings.ToUpper(raw)]; ok {
			return n, nil
		}
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < min || n > limit {
		return 0, errCronValue
	}
	if weekday && n == 7 {
		return 7, nil
	}
	return n, nil
}

func (c cronSpec) matches(t time.Time) bool {
	t = t.UTC()
	if !c.minute[t.Minute()] || !c.hour[t.Hour()] || !c.month[int(t.Month())] {
		return false
	}
	dom := c.dom[t.Day()]
	dow := c.dow[int(t.Weekday())]
	switch {
	case c.domAny && c.dowAny:
		return true
	case c.domAny:
		return dow
	case c.dowAny:
		return dom
	default:
		return dom || dow
	}
}

// next is the soonest match strictly after from, at a whole minute in UTC.
func (c cronSpec) next(from time.Time) (time.Time, bool) {
	t := from.UTC().Truncate(time.Minute).Add(time.Minute)
	limit := t.Add(32 * 24 * time.Hour)
	for t.Before(limit) {
		if c.matches(t) {
			return t, true
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}, false
}

func (c cronSpec) gaps() (time.Duration, time.Duration, error) {
	first, ok := c.next(time.Date(2023, 12, 31, 0, 0, 0, 0, time.UTC))
	if !ok {
		return 0, 0, errCronNever
	}
	prev := first
	minGap := 366 * 24 * time.Hour
	var maxGap time.Duration
	end := first.Add(400 * 24 * time.Hour)
	fires := 1
	for {
		at, ok := c.next(prev)
		if !ok || at.After(end) {
			break
		}
		gap := at.Sub(prev)
		if gap < minGap {
			minGap = gap
		}
		if gap > maxGap {
			maxGap = gap
		}
		prev = at
		fires++
	}
	if fires < 2 || minGap < time.Minute || maxGap > 30*24*time.Hour {
		return 0, 0, errCronRange
	}
	return minGap, maxGap, nil
}

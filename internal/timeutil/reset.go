package timeutil

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	resetsInPattern      = regexp.MustCompile(`(?i)resets\s+in\s+([0-9]+)\s*([hm])`)
	resetsClockPattern   = regexp.MustCompile(`(?i)resets\s+([0-9]{1,2}):([0-9]{2})`)
	resetsAmPmPattern    = regexp.MustCompile(`(?i)resets\s+([0-9]{1,2})(?::([0-9]{2}))?\s*(am|pm)(?:\s*\(([^)]+)\))?`)
	resetsOnDayPattern   = regexp.MustCompile(`(?i)resets\s+([0-9]{1,2}):([0-9]{2})\s+on\s+([0-9]{1,2})\s+([A-Za-z]{3})(?:\s*\(([^)]+)\))?`)
	resetsMonthPattern   = regexp.MustCompile(`(?i)resets\s+([A-Za-z]{3})\s+([0-9]{1,2}),\s*([0-9]{1,2})(?::([0-9]{2}))?\s*(am|pm)?(?:\s*\(([^)]+)\))?`)
	resetsMonthAtPattern = regexp.MustCompile(`(?i)resets\s+([A-Za-z]{3})\s+([0-9]{1,2})\s+at\s+([0-9]{1,2})(?::([0-9]{2}))?\s*(am|pm)(?:\s*\(([^)]+)\))?`)
	trailingSpaceRegExp  = regexp.MustCompile(`\s+`)
)

func ParseRelativeReset(input string) (time.Duration, error) {
	matches := resetsInPattern.FindStringSubmatch(strings.TrimSpace(input))
	if len(matches) != 3 {
		return 0, fmt.Errorf("relative reset not recognized: %q", input)
	}

	value, err := strconv.Atoi(matches[1])
	if err != nil {
		return 0, fmt.Errorf("invalid duration value %q: %w", matches[1], err)
	}

	unit := strings.ToLower(matches[2])
	switch unit {
	case "h":
		return time.Duration(value) * time.Hour, nil
	case "m":
		return time.Duration(value) * time.Minute, nil
	default:
		return 0, fmt.Errorf("unsupported duration unit %q", unit)
	}
}

func ParseAbsoluteReset(input string, now time.Time, fallback *time.Location) (time.Time, error) {
	trimmed := trailingSpaceRegExp.ReplaceAllString(strings.TrimSpace(input), " ")

	if parsed, ok, err := parseClockOnDay(trimmed, now, fallback); ok {
		return parsed, err
	}

	if parsed, ok, err := parseMonthDay(trimmed, now, fallback); ok {
		return parsed, err
	}

	if parsed, ok, err := parseMonthDayAt(trimmed, now, fallback); ok {
		return parsed, err
	}

	if parsed, ok, err := parseClockOnly(trimmed, now, fallback); ok {
		return parsed, err
	}

	if parsed, ok, err := parseClockAmPm(trimmed, now, fallback); ok {
		return parsed, err
	}

	return time.Time{}, fmt.Errorf("absolute reset not recognized: %q", input)
}

func parseMonthDayAt(input string, now time.Time, fallback *time.Location) (time.Time, bool, error) {
	matches := resetsMonthAtPattern.FindStringSubmatch(input)
	if len(matches) != 7 {
		return time.Time{}, false, nil
	}

	monthToken := strings.ToLower(matches[1])
	if len(monthToken) < 3 {
		return time.Time{}, true, fmt.Errorf("invalid month %q", matches[1])
	}
	monthName := strings.ToUpper(monthToken[:1]) + monthToken[1:3]

	day, err := strconv.Atoi(matches[2])
	if err != nil {
		return time.Time{}, true, fmt.Errorf("invalid day %q: %w", matches[2], err)
	}

	hour, err := strconv.Atoi(matches[3])
	if err != nil {
		return time.Time{}, true, fmt.Errorf("invalid hour %q: %w", matches[3], err)
	}

	minute := 0
	if matches[4] != "" {
		minute, err = strconv.Atoi(matches[4])
		if err != nil {
			return time.Time{}, true, fmt.Errorf("invalid minute %q: %w", matches[4], err)
		}
	}

	ampm := strings.ToLower(matches[5])
	if ampm == "pm" && hour < 12 {
		hour += 12
	}
	if ampm == "am" && hour == 12 {
		hour = 0
	}

	loc := resolveLocation(fallback)
	if matches[6] != "" {
		parsedLoc, loadErr := time.LoadLocation(strings.TrimSpace(matches[6]))
		if loadErr == nil {
			loc = parsedLoc
		}
	}

	monthValue, monthErr := time.Parse("Jan", monthName)
	if monthErr != nil {
		return time.Time{}, true, fmt.Errorf("invalid month %q: %w", monthName, monthErr)
	}

	base := now.In(loc)
	resetAt := time.Date(base.Year(), monthValue.Month(), day, hour, minute, 0, 0, loc)
	if !resetAt.After(base) {
		resetAt = time.Date(base.Year()+1, monthValue.Month(), day, hour, minute, 0, 0, loc)
	}

	return resetAt, true, nil
}

func parseClockAmPm(input string, now time.Time, fallback *time.Location) (time.Time, bool, error) {
	matches := resetsAmPmPattern.FindStringSubmatch(input)
	if len(matches) != 5 {
		return time.Time{}, false, nil
	}

	hour, err := strconv.Atoi(matches[1])
	if err != nil {
		return time.Time{}, true, fmt.Errorf("invalid hour %q: %w", matches[1], err)
	}

	minute := 0
	if matches[2] != "" {
		minute, err = strconv.Atoi(matches[2])
		if err != nil {
			return time.Time{}, true, fmt.Errorf("invalid minute %q: %w", matches[2], err)
		}
	}

	ampm := strings.ToLower(matches[3])
	if ampm == "pm" && hour < 12 {
		hour += 12
	}
	if ampm == "am" && hour == 12 {
		hour = 0
	}

	loc := resolveLocation(fallback)
	if matches[4] != "" {
		parsedLoc, loadErr := time.LoadLocation(strings.TrimSpace(matches[4]))
		if loadErr == nil {
			loc = parsedLoc
		}
	}

	base := now.In(loc)
	resetAt := time.Date(base.Year(), base.Month(), base.Day(), hour, minute, 0, 0, loc)
	if !resetAt.After(base) {
		resetAt = resetAt.Add(24 * time.Hour)
	}

	return resetAt, true, nil
}

func parseClockOnDay(input string, now time.Time, fallback *time.Location) (time.Time, bool, error) {
	matches := resetsOnDayPattern.FindStringSubmatch(input)
	if len(matches) != 6 {
		return time.Time{}, false, nil
	}

	hour, err := strconv.Atoi(matches[1])
	if err != nil {
		return time.Time{}, true, fmt.Errorf("invalid hour %q: %w", matches[1], err)
	}

	minute, err := strconv.Atoi(matches[2])
	if err != nil {
		return time.Time{}, true, fmt.Errorf("invalid minute %q: %w", matches[2], err)
	}

	day, err := strconv.Atoi(matches[3])
	if err != nil {
		return time.Time{}, true, fmt.Errorf("invalid day %q: %w", matches[3], err)
	}

	monthToken := strings.ToLower(matches[4])
	if len(monthToken) < 3 {
		return time.Time{}, true, fmt.Errorf("invalid month %q", matches[4])
	}
	monthName := strings.ToUpper(monthToken[:1]) + monthToken[1:3]
	monthValue, monthErr := time.Parse("Jan", monthName)
	if monthErr != nil {
		return time.Time{}, true, fmt.Errorf("invalid month %q: %w", monthName, monthErr)
	}

	loc := resolveLocation(fallback)
	if matches[5] != "" {
		parsedLoc, loadErr := time.LoadLocation(strings.TrimSpace(matches[5]))
		if loadErr == nil {
			loc = parsedLoc
		}
	}

	base := now.In(loc)
	resetAt := time.Date(base.Year(), monthValue.Month(), day, hour, minute, 0, 0, loc)
	if !resetAt.After(base) {
		resetAt = time.Date(base.Year()+1, monthValue.Month(), day, hour, minute, 0, 0, loc)
	}

	return resetAt, true, nil
}

func ResolveReset(input string, now time.Time, fallback *time.Location) (time.Time, int64, error) {
	if duration, err := ParseRelativeReset(input); err == nil {
		resetAt := now.Add(duration)
		return resetAt, int64(duration.Seconds()), nil
	}

	resetAt, err := ParseAbsoluteReset(input, now, fallback)
	if err != nil {
		return time.Time{}, 0, err
	}

	seconds := resetAt.Sub(now)
	if seconds < 0 {
		seconds = 0
	}

	return resetAt, int64(seconds.Seconds()), nil
}

func parseClockOnly(input string, now time.Time, fallback *time.Location) (time.Time, bool, error) {
	matches := resetsClockPattern.FindStringSubmatch(input)
	if len(matches) != 3 {
		return time.Time{}, false, nil
	}

	hour, err := strconv.Atoi(matches[1])
	if err != nil {
		return time.Time{}, true, fmt.Errorf("invalid hour %q: %w", matches[1], err)
	}

	minute, err := strconv.Atoi(matches[2])
	if err != nil {
		return time.Time{}, true, fmt.Errorf("invalid minute %q: %w", matches[2], err)
	}

	loc := resolveLocation(fallback)
	base := now.In(loc)
	resetAt := time.Date(base.Year(), base.Month(), base.Day(), hour, minute, 0, 0, loc)
	if !resetAt.After(base) {
		resetAt = resetAt.Add(24 * time.Hour)
	}

	return resetAt, true, nil
}

func parseMonthDay(input string, now time.Time, fallback *time.Location) (time.Time, bool, error) {
	matches := resetsMonthPattern.FindStringSubmatch(input)
	if len(matches) != 7 {
		return time.Time{}, false, nil
	}

	monthToken := strings.ToLower(matches[1])
	if len(monthToken) < 3 {
		return time.Time{}, true, fmt.Errorf("invalid month %q", matches[1])
	}
	monthName := strings.ToUpper(monthToken[:1]) + monthToken[1:3]
	day, err := strconv.Atoi(matches[2])
	if err != nil {
		return time.Time{}, true, fmt.Errorf("invalid day %q: %w", matches[2], err)
	}

	hour, err := strconv.Atoi(matches[3])
	if err != nil {
		return time.Time{}, true, fmt.Errorf("invalid hour %q: %w", matches[3], err)
	}

	minute := 0
	if matches[4] != "" {
		minute, err = strconv.Atoi(matches[4])
		if err != nil {
			return time.Time{}, true, fmt.Errorf("invalid minute %q: %w", matches[4], err)
		}
	}

	ampm := strings.ToLower(matches[5])
	if ampm == "pm" && hour < 12 {
		hour += 12
	}
	if ampm == "am" && hour == 12 {
		hour = 0
	}

	loc := resolveLocation(fallback)
	if matches[6] != "" {
		timezone := strings.TrimSpace(matches[6])
		parsedLoc, loadErr := time.LoadLocation(timezone)
		if loadErr != nil {
			return time.Time{}, true, fmt.Errorf("invalid timezone %q: %w", timezone, loadErr)
		}
		loc = parsedLoc
	}

	monthValue, monthErr := time.Parse("Jan", monthName)
	if monthErr != nil {
		return time.Time{}, true, fmt.Errorf("invalid month %q: %w", monthName, monthErr)
	}

	base := now.In(loc)
	resetAt := time.Date(base.Year(), monthValue.Month(), day, hour, minute, 0, 0, loc)
	if !resetAt.After(base) {
		resetAt = time.Date(base.Year()+1, monthValue.Month(), day, hour, minute, 0, 0, loc)
	}

	return resetAt, true, nil
}

func resolveLocation(fallback *time.Location) *time.Location {
	if fallback != nil {
		return fallback
	}
	return time.Local
}

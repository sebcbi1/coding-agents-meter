package timeutil

import (
	"testing"
	"time"
)

func TestParseRelativeResetHours(t *testing.T) {
	t.Parallel()

	duration, err := ParseRelativeReset("Resets in 24h")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if duration != 24*time.Hour {
		t.Fatalf("expected 24h, got %v", duration)
	}
}

func TestParseRelativeResetMinutes(t *testing.T) {
	t.Parallel()

	duration, err := ParseRelativeReset("resets in 90m")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if duration != 90*time.Minute {
		t.Fatalf("expected 90m, got %v", duration)
	}
}

func TestParseAbsoluteResetClockOnly(t *testing.T) {
	t.Parallel()

	loc := time.FixedZone("UTC+2", 2*60*60)
	now := time.Date(2026, 2, 17, 14, 0, 0, 0, loc)

	resetAt, err := ParseAbsoluteReset("resets 15:22", now, loc)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	expected := time.Date(2026, 2, 17, 15, 22, 0, 0, loc)
	if !resetAt.Equal(expected) {
		t.Fatalf("expected %v, got %v", expected, resetAt)
	}
}

func TestParseAbsoluteResetClockAmPm(t *testing.T) {
	t.Parallel()

	loc, err := time.LoadLocation("Europe/Sofia")
	if err != nil {
		t.Fatalf("failed to load location: %v", err)
	}
	now := time.Date(2026, 2, 17, 14, 0, 0, 0, loc)

	resetAt, parseErr := ParseAbsoluteReset("Resets 4pm (Europe/Sofia)", now, loc)
	if parseErr != nil {
		t.Fatalf("expected no error, got %v", parseErr)
	}

	expected := time.Date(2026, 2, 17, 16, 0, 0, 0, loc)
	if !resetAt.Equal(expected) {
		t.Fatalf("expected %v, got %v", expected, resetAt)
	}
}

func TestParseAbsoluteResetClockOnlyNextDay(t *testing.T) {
	t.Parallel()

	loc := time.FixedZone("UTC+2", 2*60*60)
	now := time.Date(2026, 2, 17, 16, 0, 0, 0, loc)

	resetAt, err := ParseAbsoluteReset("resets 15:22", now, loc)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	expected := time.Date(2026, 2, 18, 15, 22, 0, 0, loc)
	if !resetAt.Equal(expected) {
		t.Fatalf("expected %v, got %v", expected, resetAt)
	}
}

func TestParseAbsoluteResetWithMonthAndTimezone(t *testing.T) {
	t.Parallel()

	loc, err := time.LoadLocation("Europe/Sofia")
	if err != nil {
		t.Fatalf("failed to load location: %v", err)
	}

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, loc)
	resetAt, parseErr := ParseAbsoluteReset("Resets Feb 24, 11am (Europe/Sofia)", now, time.UTC)
	if parseErr != nil {
		t.Fatalf("expected no error, got %v", parseErr)
	}

	expected := time.Date(2026, 2, 24, 11, 0, 0, 0, loc)
	if !resetAt.Equal(expected) {
		t.Fatalf("expected %v, got %v", expected, resetAt)
	}
}

func TestParseAbsoluteResetWithMonthAtFormat(t *testing.T) {
	t.Parallel()

	loc, err := time.LoadLocation("Europe/Sofia")
	if err != nil {
		t.Fatalf("failed to load location: %v", err)
	}

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, loc)
	resetAt, parseErr := ParseAbsoluteReset("Resets Feb 24 at 11am (Europe/Sofia)", now, time.UTC)
	if parseErr != nil {
		t.Fatalf("expected no error, got %v", parseErr)
	}

	expected := time.Date(2026, 2, 24, 11, 0, 0, 0, loc)
	if !resetAt.Equal(expected) {
		t.Fatalf("expected %v, got %v", expected, resetAt)
	}
}

func TestResolveResetRelative(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, time.UTC)
	resetAt, seconds, err := ResolveReset("Resets in 24h", now, time.UTC)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	expected := now.Add(24 * time.Hour)
	if !resetAt.Equal(expected) {
		t.Fatalf("expected %v, got %v", expected, resetAt)
	}

	if seconds != 86400 {
		t.Fatalf("expected 86400 seconds, got %d", seconds)
	}
}

func TestResolveResetAbsolute(t *testing.T) {
	t.Parallel()

	loc := time.FixedZone("UTC+2", 2*60*60)
	now := time.Date(2026, 2, 17, 14, 0, 0, 0, loc)

	resetAt, seconds, err := ResolveReset("resets 15:22", now, loc)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	expected := time.Date(2026, 2, 17, 15, 22, 0, 0, loc)
	if !resetAt.Equal(expected) {
		t.Fatalf("expected %v, got %v", expected, resetAt)
	}

	if seconds != int64((82 * time.Minute).Seconds()) {
		t.Fatalf("expected 4920 seconds, got %d", seconds)
	}
}

func TestParseAbsoluteResetClockOnDay(t *testing.T) {
	t.Parallel()

	loc := time.FixedZone("UTC+2", 2*60*60)
	now := time.Date(2026, 2, 17, 14, 0, 0, 0, loc)

	resetAt, err := ParseAbsoluteReset("resets 14:26 on 23 Feb", now, loc)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	expected := time.Date(2026, 2, 23, 14, 26, 0, 0, loc)
	if !resetAt.Equal(expected) {
		t.Fatalf("expected %v, got %v", expected, resetAt)
	}
}

func TestParseRelativeResetInvalid(t *testing.T) {
	t.Parallel()

	if _, err := ParseRelativeReset("resets tomorrow"); err == nil {
		t.Fatal("expected parse error for invalid relative reset")
	}
}

func TestParseAbsoluteResetInvalidTimezone(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, time.UTC)
	_, err := ParseAbsoluteReset("Resets Feb 24, 11am (Nope/Nope)", now, time.UTC)
	if err == nil {
		t.Fatal("expected invalid timezone error")
	}
}

func TestParseAbsoluteResetYearRollover(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC)
	resetAt, err := ParseAbsoluteReset("Resets Jan 1, 1am", now, time.UTC)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	expected := time.Date(2027, 1, 1, 1, 0, 0, 0, time.UTC)
	if !resetAt.Equal(expected) {
		t.Fatalf("expected %v, got %v", expected, resetAt)
	}
}

func TestResolveResetInvalid(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, time.UTC)
	_, _, err := ResolveReset("unknown format", now, time.UTC)
	if err == nil {
		t.Fatal("expected resolve reset error")
	}
}

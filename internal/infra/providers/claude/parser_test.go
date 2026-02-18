package claude

import (
	"testing"
	"time"

	"aiusage/internal/domain/usage"
)

func TestParserParse(t *testing.T) {
	t.Parallel()

	raw := `Current session
[████████░░] 0% used
Resets 4pm (Europe/Sofia)

Current week (all models)
[████████░░] 0% used
Resets Feb 24, 11am (Europe/Sofia)`

	loc, err := time.LoadLocation("Europe/Sofia")
	if err != nil {
		t.Fatalf("failed loading location: %v", err)
	}
	now := time.Date(2026, 2, 17, 14, 0, 0, 0, loc)

	windows, err := NewParser().Parse(raw, now, loc)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(windows) != 2 {
		t.Fatalf("expected 2 windows, got %d", len(windows))
	}

	for _, window := range windows {
		if window.Window == usage.WindowRolling5H && (window.UsedPercent == nil || *window.UsedPercent != 0) {
			t.Fatalf("expected rolling_5h used 0, got %v", window.UsedPercent)
		}
		if window.Window == usage.WindowWeekly && (window.UsedPercent == nil || *window.UsedPercent != 0) {
			t.Fatalf("expected weekly used 0, got %v", window.UsedPercent)
		}
	}
}

func TestSectionForHeadingWeekly(t *testing.T) {
	t.Parallel()

	raw := `Current session
[████████░░] 0% used
Resets 4pm (Europe/Sofia)

Current week (all models)
[████████░░] 0% used
Resets Feb 24, 11am (Europe/Sofia)`

	section := sectionForHeading(raw, "Current week", nil)
	if section == "" {
		t.Fatal("expected weekly section to be found")
	}
	if sectionForHeading(raw, "Current session", []string{"Current week"}) == "" {
		t.Fatal("expected session section to be found")
	}
}

func TestParserParseWithANSI(t *testing.T) {
	t.Parallel()

	raw := "\x1b[2J\x1b[HCurrent session\r\n[████████░░] 0% used\r\nResets 4pm (Europe/Sofia)\r\n\r\nCurrent week (all models)\r\n[████████░░] 0% used\r\nResets Feb 24, 11am (Europe/Sofia)"

	loc, err := time.LoadLocation("Europe/Sofia")
	if err != nil {
		t.Fatalf("failed loading location: %v", err)
	}
	now := time.Date(2026, 2, 17, 14, 0, 0, 0, loc)

	windows, err := NewParser().Parse(raw, now, loc)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(windows) != 2 {
		t.Fatalf("expected 2 windows, got %d", len(windows))
	}
}

func TestParserParseWithCompactResetTokens(t *testing.T) {
	t.Parallel()

	raw := `Current session
0%used
Reses9pm (Europe/Sofia)

Currentweek(allmodels)
4%used
ResetsFeb24at11am(Europe/Sofia)`

	loc, err := time.LoadLocation("Europe/Sofia")
	if err != nil {
		t.Fatalf("failed loading location: %v", err)
	}
	now := time.Date(2026, 2, 17, 14, 0, 0, 0, loc)

	windows, err := NewParser().Parse(raw, now, loc)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(windows) != 2 {
		t.Fatalf("expected 2 windows, got %d", len(windows))
	}
}

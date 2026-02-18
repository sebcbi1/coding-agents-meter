package gemini

import (
	"testing"
	"time"

	"aiusage/internal/domain/usage"
)

func TestParserParse(t *testing.T) {
	t.Parallel()

	raw := `Model Usage            Reqs      Usage left
gemini-2.5-flash       -         100.0% (Resets in 24h)
gemini-2.5-pro         -          90.0% (Resets in 24h)`

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, time.UTC)
	windows, err := NewParser().Parse(raw, now, time.UTC)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(windows) != 2 {
		t.Fatalf("expected 2 model windows, got %d", len(windows))
	}

	if windows[0].Window != usage.WindowID("daily:gemini-2.5-flash") {
		t.Fatalf("expected first model window, got %s", windows[0].Window)
	}

	if windows[1].Window != usage.WindowID("daily:gemini-2.5-pro") {
		t.Fatalf("expected second model window, got %s", windows[1].Window)
	}

	if windows[1].UsedPercent == nil || *windows[1].UsedPercent != 10 {
		t.Fatalf("expected used percent 10, got %v", windows[1].UsedPercent)
	}
}

func TestParserParseWithANSIAndCompoundReset(t *testing.T) {
	t.Parallel()

	raw := "\x1b[2J\x1b[HSession Stats\nModel Usage Reqs Usage left\ngemini-2.5-flash - 96.5% (Resets in 20h 38…)\ngemini-2.5-pro - 100.0% (Resets in 24h)"

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, time.UTC)
	windows, err := NewParser().Parse(raw, now, time.UTC)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(windows) != 2 {
		t.Fatalf("expected 2 model windows, got %d", len(windows))
	}

	window := windows[0]
	if window.Window != usage.WindowID("daily:gemini-2.5-flash") {
		t.Fatalf("expected flash window, got %s", window.Window)
	}

	if window.UsedPercent == nil || *window.UsedPercent != 3.5 {
		t.Fatalf("expected used percent 3.5, got %v", window.UsedPercent)
	}

	if window.TimeLeftSeconds == nil || *window.TimeLeftSeconds <= 0 {
		t.Fatalf("expected positive time left, got %v", window.TimeLeftSeconds)
	}
}

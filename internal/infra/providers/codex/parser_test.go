package codex

import (
	"testing"
	"time"

	"aiusage/internal/domain/usage"
)

func TestParserParse(t *testing.T) {
	t.Parallel()

	raw := `5h limit: [█████████░] 93% left (resets 15:22)
Weekly limit: [█████████░] 91% left (resets 14:26 on 23 Feb)`

	loc := time.FixedZone("UTC+2", 2*60*60)
	now := time.Date(2026, 2, 17, 14, 0, 0, 0, loc)

	windows, err := NewParser().Parse(raw, now, loc)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(windows) != 2 {
		t.Fatalf("expected 2 windows, got %d", len(windows))
	}

	for _, window := range windows {
		if window.Window == usage.WindowRolling5H {
			if window.UsedPercent == nil || *window.UsedPercent != 7 {
				t.Fatalf("expected 7 used percent for 5h, got %v", window.UsedPercent)
			}
		}
		if window.Window == usage.WindowWeekly {
			if window.UsedPercent == nil || *window.UsedPercent != 9 {
				t.Fatalf("expected 9 used percent for weekly, got %v", window.UsedPercent)
			}
		}
	}
}

func TestParserParseWithANSI(t *testing.T) {
	t.Parallel()

	raw := "\x1b[2J\x1b[H5h limit: [█████████░] 93% left (resets 15:22)\r\nWeekly limit: [█████████░] 91% left (resets 14:26 on 23 Feb)"

	loc := time.FixedZone("UTC+2", 2*60*60)
	now := time.Date(2026, 2, 17, 14, 0, 0, 0, loc)

	windows, err := NewParser().Parse(raw, now, loc)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(windows) != 2 {
		t.Fatalf("expected 2 windows, got %d", len(windows))
	}
}

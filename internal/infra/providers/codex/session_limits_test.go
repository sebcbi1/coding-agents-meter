package codex

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"aiusage/internal/domain/usage"
)

func TestExtractLatestSessionWindows(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("CODEX_HOME", temp)

	sessions := filepath.Join(temp, "sessions", "2026", "02", "17")
	if err := os.MkdirAll(sessions, 0o755); err != nil {
		t.Fatalf("mkdir sessions: %v", err)
	}

	path := filepath.Join(sessions, "rollout-test.jsonl")
	content := "{\"type\":\"event_msg\",\"payload\":{\"type\":\"token_count\",\"rate_limits\":{\"primary\":{\"used_percent\":43,\"window_minutes\":300,\"resets_at\":1771334530},\"secondary\":{\"used_percent\":20,\"window_minutes\":10080,\"resets_at\":1771849611}}}}\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write session: %v", err)
	}

	now := time.Date(2026, 2, 17, 12, 0, 0, 0, time.UTC)
	windows, err := ExtractLatestSessionWindows(now, time.UTC)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(windows) != 2 {
		t.Fatalf("expected 2 windows, got %d", len(windows))
	}

	found5h := false
	foundWeekly := false
	for _, window := range windows {
		if window.Window == usage.WindowRolling5H {
			found5h = true
		}
		if window.Window == usage.WindowWeekly {
			foundWeekly = true
		}
	}

	if !found5h || !foundWeekly {
		t.Fatalf("expected rolling_5h and weekly windows, got %+v", windows)
	}
}

package usage

import "testing"

func TestEnsureCanonicalWindowsAddsMissing(t *testing.T) {
	t.Parallel()

	snapshot := ProviderSnapshot{
		ID:     "codex",
		Status: ProviderStatusOK,
		Windows: []UsageWindow{
			UnknownWindow(WindowRolling5H, "existing"),
		},
	}

	updated := EnsureRequiredWindows(snapshot, RequiredWindowsForProvider(snapshot.ID), "missing")

	has5h := false
	hasWeekly := false

	for _, window := range updated.Windows {
		switch window.Window {
		case WindowRolling5H:
			has5h = true
		case WindowWeekly:
			hasWeekly = true
		}
	}

	if !has5h || !hasWeekly {
		t.Fatalf("expected rolling_5h and weekly, got %+v", updated.Windows)
	}
}

func TestEnsureCanonicalWindowsDoesNotDuplicate(t *testing.T) {
	t.Parallel()

	snapshot := ProviderSnapshot{
		ID:     "codex",
		Status: ProviderStatusOK,
		Windows: []UsageWindow{
			UnknownWindow(WindowRolling5H, "x"),
			UnknownWindow(WindowWeekly, "x"),
		},
	}

	updated := EnsureRequiredWindows(snapshot, RequiredWindowsForProvider(snapshot.ID), "missing")
	if len(updated.Windows) != 2 {
		t.Fatalf("expected exactly 2 windows, got %d", len(updated.Windows))
	}
}

func TestEnsureRequiredWindowsSkipsGemini(t *testing.T) {
	t.Parallel()

	snapshot := ProviderSnapshot{
		ID:     "gemini",
		Status: ProviderStatusOK,
		Windows: []UsageWindow{
			UnknownWindow(WindowID("daily:gemini-2.5-flash"), "x"),
		},
	}

	updated := EnsureRequiredWindows(snapshot, RequiredWindowsForProvider(snapshot.ID), "missing")
	if len(updated.Windows) != 1 {
		t.Fatalf("expected unchanged windows for gemini, got %d", len(updated.Windows))
	}
}

package usage

import (
	"testing"
	"time"
)

func TestPercentsFromUsed(t *testing.T) {
	t.Parallel()

	used, left, err := PercentsFromUsed(42)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if used != 42 {
		t.Fatalf("expected used 42, got %v", used)
	}

	if left != 58 {
		t.Fatalf("expected left 58, got %v", left)
	}
}

func TestPercentsFromLeft(t *testing.T) {
	t.Parallel()

	used, left, err := PercentsFromLeft(93)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if used != 7 {
		t.Fatalf("expected used 7, got %v", used)
	}

	if left != 93 {
		t.Fatalf("expected left 93, got %v", left)
	}
}

func TestPercentsFromUsedOutOfRange(t *testing.T) {
	t.Parallel()

	_, _, err := PercentsFromUsed(101)
	if err == nil {
		t.Fatal("expected error for out-of-range percent")
	}
}

func TestTimeLeftSecondsClampsToZero(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 15, 0, 0, 0, time.UTC)
	resetAt := now.Add(-5 * time.Minute)

	seconds := TimeLeftSeconds(now, resetAt)
	if seconds != 0 {
		t.Fatalf("expected 0, got %d", seconds)
	}
}

func TestUnknownWindow(t *testing.T) {
	t.Parallel()

	w := UnknownWindow(WindowWeekly, "not available")

	if w.Status != WindowStatusUnknown {
		t.Fatalf("expected status unknown, got %s", w.Status)
	}

	if w.Reason == nil || *w.Reason != "not available" {
		t.Fatalf("expected reason 'not available', got %v", w.Reason)
	}

	if w.UsedPercent != nil || w.LeftPercent != nil || w.ResetAt != nil || w.TimeLeftSeconds != nil {
		t.Fatal("expected unknown window metrics to be nil")
	}
}

func TestKnownWindowFromLeft(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, time.UTC)
	resetAt := now.Add(2 * time.Hour)

	w, err := KnownWindowFromLeft(WindowRolling5H, 93, resetAt, now, SourceCLIStatus, ConfidenceHigh)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if w.UsedPercent == nil || *w.UsedPercent != 7 {
		t.Fatalf("expected used 7, got %v", w.UsedPercent)
	}

	if w.LeftPercent == nil || *w.LeftPercent != 93 {
		t.Fatalf("expected left 93, got %v", w.LeftPercent)
	}

	if w.TimeLeftSeconds == nil || *w.TimeLeftSeconds != int64((2*time.Hour).Seconds()) {
		t.Fatalf("expected time left 7200, got %v", w.TimeLeftSeconds)
	}
}

func TestKnownWindowFromUsed(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, time.UTC)
	resetAt := now.Add(30 * time.Minute)

	w, err := KnownWindowFromUsed(WindowWeekly, 9, resetAt, now, SourceCLIUsage, ConfidenceMedium)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if w.UsedPercent == nil || *w.UsedPercent != 9 {
		t.Fatalf("expected used 9, got %v", w.UsedPercent)
	}

	if w.LeftPercent == nil || *w.LeftPercent != 91 {
		t.Fatalf("expected left 91, got %v", w.LeftPercent)
	}

	if w.TimeLeftSeconds == nil || *w.TimeLeftSeconds != int64((30*time.Minute).Seconds()) {
		t.Fatalf("expected time left 1800, got %v", w.TimeLeftSeconds)
	}
}

func TestReportExitCode(t *testing.T) {
	t.Parallel()

	reportOK := Report{Providers: []ProviderSnapshot{{ID: "codex", Status: ProviderStatusOK, Windows: []UsageWindow{UnknownWindow(WindowRolling3H, "x")}}}}
	if code := ReportExitCode(reportOK); code != 0 {
		t.Fatalf("expected code 0, got %d", code)
	}

	reportPartial := Report{Providers: []ProviderSnapshot{{ID: "codex", Status: ProviderStatusUnknown, Windows: []UsageWindow{UnknownWindow(WindowRolling3H, "x")}}}}
	if code := ReportExitCode(reportPartial); code != 1 {
		t.Fatalf("expected code 1, got %d", code)
	}

	reportFailure := Report{Providers: nil}
	if code := ReportExitCode(reportFailure); code != 2 {
		t.Fatalf("expected code 2, got %d", code)
	}
}

func TestBuildReport(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 12, 0, 0, 0, time.UTC)
	report := BuildReport(now, "UTC", []ProviderSnapshot{{ID: "codex", Status: ProviderStatusOK}})

	if report.SchemaVersion != SchemaVersion {
		t.Fatalf("expected schema version %s, got %s", SchemaVersion, report.SchemaVersion)
	}

	if !report.GeneratedAt.Equal(now) {
		t.Fatalf("expected generated_at %v, got %v", now, report.GeneratedAt)
	}

	if report.Timezone != "UTC" {
		t.Fatalf("expected timezone UTC, got %s", report.Timezone)
	}

	if len(report.Providers) != 1 {
		t.Fatalf("expected one provider, got %d", len(report.Providers))
	}
}

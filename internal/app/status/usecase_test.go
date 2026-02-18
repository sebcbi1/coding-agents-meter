package status

import (
	"context"
	"errors"
	"testing"
	"time"

	"aiusage/internal/domain/usage"
	"aiusage/internal/infra/clock"
)

type stubProvider struct {
	id       string
	snapshot usage.ProviderSnapshot
	err      error
	delay    time.Duration
}

func (s stubProvider) ID() string {
	return s.id
}

func (s stubProvider) Collect(context.Context, time.Time, *time.Location) (usage.ProviderSnapshot, error) {
	if s.delay > 0 {
		time.Sleep(s.delay)
	}
	if s.err != nil {
		return usage.ProviderSnapshot{}, s.err
	}
	return s.snapshot, nil
}

func TestUseCaseExecuteRunsProvidersInParallel(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 12, 0, 0, 0, time.UTC)
	providers := []Provider{
		stubProvider{id: "claude-code", snapshot: usage.ProviderSnapshot{ID: "claude-code", Status: usage.ProviderStatusOK}, delay: 200 * time.Millisecond},
		stubProvider{id: "codex", snapshot: usage.ProviderSnapshot{ID: "codex", Status: usage.ProviderStatusOK}, delay: 200 * time.Millisecond},
		stubProvider{id: "gemini", snapshot: usage.ProviderSnapshot{ID: "gemini", Status: usage.ProviderStatusOK}, delay: 200 * time.Millisecond},
	}

	start := time.Now()
	_, err := UseCase{
		Providers: providers,
		Clock:     clock.Fixed{Current: now},
	}.Execute(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	elapsed := time.Since(start)
	// If sequential, this would be around 600ms. We expect close to one provider delay.
	if elapsed > 400*time.Millisecond {
		t.Fatalf("expected parallel execution (<400ms), got %s", elapsed)
	}
}

func TestUseCaseExecuteAddsRequiredWindowsForCodex(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 12, 0, 0, 0, time.UTC)
	provider := stubProvider{
		id: "codex",
		snapshot: usage.ProviderSnapshot{
			ID:     "codex",
			Status: usage.ProviderStatusOK,
			Windows: []usage.UsageWindow{
				usage.UnknownWindow(usage.WindowRolling5H, "5h only"),
			},
		},
	}

	report, err := UseCase{
		Providers: []Provider{provider},
		Clock:     clock.Fixed{Current: now},
	}.Execute(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(report.Providers) != 1 {
		t.Fatalf("expected one provider, got %d", len(report.Providers))
	}

	windows := report.Providers[0].Windows
	if len(windows) != 2 {
		t.Fatalf("expected 2 required windows, got %d", len(windows))
	}
}

func TestUseCaseExecuteKeepsGeminiModelWindows(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 12, 0, 0, 0, time.UTC)
	provider := stubProvider{
		id: "gemini",
		snapshot: usage.ProviderSnapshot{
			ID:     "gemini",
			Status: usage.ProviderStatusOK,
			Windows: []usage.UsageWindow{
				usage.UnknownWindow(usage.WindowID("daily:gemini-2.5-flash"), "x"),
			},
		},
	}

	report, err := UseCase{
		Providers: []Provider{provider},
		Clock:     clock.Fixed{Current: now},
	}.Execute(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	windows := report.Providers[0].Windows
	if len(windows) != 1 {
		t.Fatalf("expected unchanged model windows, got %d", len(windows))
	}
}

func TestUseCaseExecuteProviderError(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 12, 0, 0, 0, time.UTC)
	provider := stubProvider{id: "codex", err: errors.New("boom")}

	report, err := UseCase{
		Providers: []Provider{provider},
		Clock:     clock.Fixed{Current: now},
	}.Execute(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if report.Providers[0].Status != usage.ProviderStatusError {
		t.Fatalf("expected provider error status, got %s", report.Providers[0].Status)
	}

	if report.Providers[0].Error == nil {
		t.Fatal("expected provider error details")
	}
}

func TestUseCaseExecuteInvalidTimezone(t *testing.T) {
	t.Parallel()

	_, err := UseCase{
		Providers: []Provider{},
		Timezone:  "not/a-timezone",
		Clock:     clock.Fixed{Current: time.Now()},
	}.Execute(context.Background())
	if err == nil {
		t.Fatal("expected invalid timezone error")
	}
}

func TestTimeoutForProviderProviderMinimums(t *testing.T) {
	t.Parallel()

	if got := timeoutForProvider("claude-code", 10*time.Second); got != 20*time.Second {
		t.Fatalf("expected 20s claude timeout, got %s", got)
	}

	if got := timeoutForProvider("claude-code", 25*time.Second); got != 25*time.Second {
		t.Fatalf("expected unchanged claude timeout, got %s", got)
	}

	if got := timeoutForProvider("gemini", 10*time.Second); got != 20*time.Second {
		t.Fatalf("expected 20s gemini timeout, got %s", got)
	}

	if got := timeoutForProvider("gemini", 25*time.Second); got != 25*time.Second {
		t.Fatalf("expected unchanged gemini timeout, got %s", got)
	}

	if got := timeoutForProvider("codex", 10*time.Second); got != 10*time.Second {
		t.Fatalf("expected unchanged non-gemini timeout, got %s", got)
	}
}

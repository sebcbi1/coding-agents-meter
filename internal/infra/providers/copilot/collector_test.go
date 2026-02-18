package copilot

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"aiusage/internal/domain/usage"
	"aiusage/internal/infra/runner"
)

func TestParseUserInfo(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 18, 10, 0, 0, 0, time.UTC)
	loc := time.FixedZone("UTC+2", 2*3600)

	raw := `{
	  "quota_reset_date": "2026-03-01T00:00:00Z",
	  "quota_snapshots": {
	    "premium_interactions": {
	      "entitlement": 300,
	      "remaining": 282,
	      "percent_remaining": 94,
	      "overage_count": 0,
	      "overage_permitted": true,
	      "unlimited": false
	    }
	  }
	}`

	windows, err := parseUserInfo(raw, now, loc)
	if err != nil {
		t.Fatalf("parseUserInfo returned error: %v", err)
	}

	if len(windows) != 1 {
		t.Fatalf("expected 1 window, got %d", len(windows))
	}

	w := windows[0]
	if w.Window != usage.WindowPremiumMonthly {
		t.Fatalf("expected window %q, got %q", usage.WindowPremiumMonthly, w.Window)
	}
	if w.UsedPercent == nil || *w.UsedPercent != 6 {
		t.Fatalf("expected used_percent=6, got %v", w.UsedPercent)
	}
	if w.LeftPercent == nil || *w.LeftPercent != 94 {
		t.Fatalf("expected left_percent=94, got %v", w.LeftPercent)
	}
	if w.Status != usage.WindowStatusOK {
		t.Fatalf("expected status ok, got %q", w.Status)
	}
	if w.Source != usage.SourceCLIStatus {
		t.Fatalf("expected source cli_status, got %q", w.Source)
	}
	if w.Confidence != usage.ConfidenceHigh {
		t.Fatalf("expected confidence high, got %q", w.Confidence)
	}
	if w.RawExcerpt == nil || !strings.Contains(*w.RawExcerpt, "premium interactions") {
		t.Fatalf("expected raw_excerpt to include premium interactions, got %v", w.RawExcerpt)
	}
}

func TestParseUserInfoDateOnlyReset(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 18, 10, 0, 0, 0, time.UTC)
	loc := time.FixedZone("UTC+2", 2*3600)

	raw := `{
	  "quota_reset_date": "2026-03-01",
	  "quota_snapshots": {
	    "premium_interactions": {
	      "entitlement": 100,
	      "remaining": 50
	    }
	  }
	}`

	windows, err := parseUserInfo(raw, now, loc)
	if err != nil {
		t.Fatalf("parseUserInfo returned error: %v", err)
	}

	w := windows[0]
	if w.LeftPercent == nil || *w.LeftPercent != 50 {
		t.Fatalf("expected left_percent=50, got %v", w.LeftPercent)
	}
	if w.ResetAt == nil {
		t.Fatalf("expected reset_at")
	}
	if w.ResetAt.Format("2006-01-02") != "2026-03-01" {
		t.Fatalf("unexpected reset date: %s", w.ResetAt.Format(time.RFC3339))
	}
}

func TestParseUserInfoUnlimited(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 18, 10, 0, 0, 0, time.UTC)

	raw := `{
	  "quota_reset_date": "2026-03-01T00:00:00Z",
	  "quota_snapshots": {
	    "premium_interactions": {
	      "unlimited": true
	    }
	  }
	}`

	windows, err := parseUserInfo(raw, now, time.UTC)
	if err != nil {
		t.Fatalf("parseUserInfo returned error: %v", err)
	}

	w := windows[0]
	if w.LeftPercent == nil || *w.LeftPercent != 100 {
		t.Fatalf("expected left_percent=100, got %v", w.LeftPercent)
	}
	if w.UsedPercent == nil || *w.UsedPercent != 0 {
		t.Fatalf("expected used_percent=0, got %v", w.UsedPercent)
	}
}

func TestCollectUsesEnvOverride(t *testing.T) {
	now := time.Date(2026, 2, 18, 10, 0, 0, 0, time.UTC)
	raw := `{
	  "quota_reset_date": "2026-03-01T00:00:00Z",
	  "quota_snapshots": {
	    "premium_interactions": {
	      "percent_remaining": 75
	    }
	  }
	}`

	t.Setenv(userJSONEnvKey, raw)

	c := NewCollector()
	c.runner = runner.StubCommandRunner{Err: fmt.Errorf("runner should not be called")}

	snapshot, err := c.Collect(context.Background(), now, time.UTC)
	if err != nil {
		t.Fatalf("Collect returned error: %v", err)
	}

	if snapshot.Status != usage.ProviderStatusOK {
		t.Fatalf("expected status ok, got %q", snapshot.Status)
	}
	if len(snapshot.Windows) != 1 {
		t.Fatalf("expected 1 window, got %d", len(snapshot.Windows))
	}
}

func TestCollectViaAPI(t *testing.T) {
	now := time.Date(2026, 2, 18, 10, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		if got := r.Header.Get("Authorization"); got != "token env-token" {
			http.Error(w, "auth", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"quota_reset_date":"2026-03-01T00:00:00Z",
			"quota_snapshots":{
				"premium_interactions":{
					"percent_remaining":88.5,
					"entitlement":300,
					"remaining":266
				}
			}
		}`))
	}))
	defer srv.Close()

	t.Setenv("GH_TOKEN", "env-token")

	c := NewCollector()
	c.userURL = srv.URL

	snapshot, err := c.Collect(context.Background(), now, time.UTC)
	if err != nil {
		t.Fatalf("Collect returned error: %v", err)
	}

	if snapshot.Status != usage.ProviderStatusOK {
		t.Fatalf("expected status ok, got %q", snapshot.Status)
	}
	if snapshot.Windows[0].Window != usage.WindowPremiumMonthly {
		t.Fatalf("expected monthly, got %q", snapshot.Windows[0].Window)
	}
	if snapshot.Windows[0].LeftPercent == nil || *snapshot.Windows[0].LeftPercent != 88.5 {
		t.Fatalf("expected left_percent=88.5, got %v", snapshot.Windows[0].LeftPercent)
	}
}

func TestResolveGitHubTokenFallsBackToGhAuthToken(t *testing.T) {
	c := NewCollector()
	c.runner = runner.StubCommandRunner{Output: " gh-token \n"}

	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")

	token, err := c.resolveGitHubToken(context.Background())
	if err != nil {
		t.Fatalf("resolveGitHubToken returned error: %v", err)
	}
	if token != "gh-token" {
		t.Fatalf("expected gh-token, got %q", token)
	}
}

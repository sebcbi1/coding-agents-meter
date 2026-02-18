package zai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"aiusage/internal/domain/usage"
)

func TestParseQuotaJSON(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 2, 18, 10, 0, 0, 0, time.UTC)
	loc := time.FixedZone("UTC+2", 2*3600)

	raw := `{
	  "code": 0,
	  "data": {
	    "limits": [
	      {"type":"TOKENS_LIMIT","percentage":12.5,"usage":1000,"currentValue":125,"remaining":875},
	      {"type":"TIME_LIMIT","percentage":40,"usage":100,"currentValue":40,"remaining":60,"nextResetTime":1772642572982}
	    ]
	  }
	}`

	windows, err := parseQuotaJSON(raw, now, loc)
	if err != nil {
		t.Fatalf("parseQuotaJSON error: %v", err)
	}
	if len(windows) != 2 {
		t.Fatalf("expected 2 windows, got %d", len(windows))
	}

	if windows[0].Window != usage.WindowRolling5H {
		t.Fatalf("expected first rolling_5h, got %q", windows[0].Window)
	}
	if windows[0].UsedPercent == nil || *windows[0].UsedPercent != 12.5 {
		t.Fatalf("expected 12.5 used for rolling_5h, got %v", windows[0].UsedPercent)
	}
	if windows[1].Window != usage.WindowPremiumMonthly {
		t.Fatalf("expected second monthly, got %q", windows[1].Window)
	}
	if windows[1].ResetAt == nil {
		t.Fatalf("expected reset_at for TIME_LIMIT from nextResetTime")
	}
}

func TestParseQuotaJSONCode200Success(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 2, 18, 10, 0, 0, 0, time.UTC)

	raw := `{
	  "code": 200,
	  "msg": "Operation successful",
	  "success": true,
	  "data": {
	    "limits": [
	      {"type":"TOKENS_LIMIT","percentage":9.3}
	    ]
	  }
	}`

	windows, err := parseQuotaJSON(raw, now, time.UTC)
	if err != nil {
		t.Fatalf("parseQuotaJSON error: %v", err)
	}
	if len(windows) != 1 {
		t.Fatalf("expected 1 window, got %d", len(windows))
	}
	if windows[0].UsedPercent == nil || *windows[0].UsedPercent != 9.3 {
		t.Fatalf("expected used 9.3, got %v", windows[0].UsedPercent)
	}
}

func TestCollectFetchesAPI(t *testing.T) {
	now := time.Date(2026, 2, 18, 10, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer ztoken" {
			http.Error(w, "auth", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"data":{"limits":[{"type":"TOKENS_LIMIT","percentage":10}]}}`))
	}))
	defer srv.Close()

	t.Setenv("ZAI_API_KEY", "ztoken")

	c := NewCollector()
	c.url = srv.URL

	snapshot, err := c.Collect(context.Background(), now, time.UTC)
	if err != nil {
		t.Fatalf("Collect error: %v", err)
	}
	if snapshot.Status != usage.ProviderStatusOK {
		t.Fatalf("expected ok, got %q", snapshot.Status)
	}
	if len(snapshot.Windows) != 1 {
		t.Fatalf("expected one window, got %d", len(snapshot.Windows))
	}
}

func TestCollectEnvOverride(t *testing.T) {
	now := time.Date(2026, 2, 18, 10, 0, 0, 0, time.UTC)
	t.Setenv(quotaEnvKey, `{"code":0,"data":{"limits":[{"type":"TIME_LIMIT","percentage":25}]}}`)

	c := NewCollector()
	snapshot, err := c.Collect(context.Background(), now, time.UTC)
	if err != nil {
		t.Fatalf("Collect error: %v", err)
	}
	if snapshot.Status != usage.ProviderStatusOK {
		t.Fatalf("expected ok, got %q", snapshot.Status)
	}
	if snapshot.Windows[0].Window != usage.WindowPremiumMonthly {
		t.Fatalf("expected monthly, got %q", snapshot.Windows[0].Window)
	}
}

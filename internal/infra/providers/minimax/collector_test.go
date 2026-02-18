package minimax

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"aiusage/internal/domain/usage"
)

func TestParseRemainsJSON(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 18, 10, 0, 0, 0, time.UTC)
	raw := `{
	  "base_resp": {"status_code": 0, "status_msg": "ok"},
	  "model_remains": [{
	    "model_name": "MiniMax-M2.5",
	    "current_interval_total_count": 300,
	    "current_interval_usage_count": 282,
	    "remains_time": 7200000,
	    "end_time": "2026-02-18T12:00:00Z"
	  }]
	}`

	windows, err := parseRemainsJSON(raw, now, time.UTC)
	if err != nil {
		t.Fatalf("parseRemainsJSON error: %v", err)
	}
	if len(windows) != 1 {
		t.Fatalf("expected 1 window, got %d", len(windows))
	}
	w := windows[0]
	if w.Window != usage.WindowRolling5H {
		t.Fatalf("expected rolling_5h, got %q", w.Window)
	}
	if w.LeftPercent == nil || *w.LeftPercent != 94 {
		t.Fatalf("expected left 94, got %v", w.LeftPercent)
	}
	if w.UsedPercent == nil || *w.UsedPercent != 6 {
		t.Fatalf("expected used 6, got %v", w.UsedPercent)
	}
}

func TestParseRemainsJSONNumericEndTime(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 18, 10, 0, 0, 0, time.UTC)
	// end_time as unix milliseconds
	raw := `{
	  "base_resp": {"status_code": 0, "status_msg": "ok"},
	  "model_remains": [{
	    "model_name": "MiniMax-M2.5",
	    "current_interval_total_count": 100,
	    "current_interval_usage_count": 80,
	    "remains_time": 3600000,
	    "end_time": 1772642572982
	  }]
	}`

	windows, err := parseRemainsJSON(raw, now, time.UTC)
	if err != nil {
		t.Fatalf("parseRemainsJSON error: %v", err)
	}
	if len(windows) != 1 {
		t.Fatalf("expected 1 window, got %d", len(windows))
	}
	if windows[0].ResetAt == nil {
		t.Fatalf("expected reset_at to be parsed from numeric end_time")
	}
}

func TestCollectFetchesAPIWithGroupID(t *testing.T) {
	now := time.Date(2026, 2, 18, 10, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer t123" {
			http.Error(w, "auth", http.StatusUnauthorized)
			return
		}
		if r.URL.Query().Get("GroupId") != "g-1" {
			http.Error(w, "missing group", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"base_resp":{"status_code":0},"model_remains":[{"model_name":"MiniMax-M2.5","current_interval_total_count":100,"current_interval_usage_count":60,"remains_time":3600000}]}`))
	}))
	defer srv.Close()

	t.Setenv("MINIMAX_API_KEY", "t123")
	t.Setenv("MINIMAX_GROUP_ID", "g-1")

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
	t.Setenv(remainsEnvKey, `{"base_resp":{"status_code":0},"model_remains":[{"model_name":"MiniMax-M2.5","current_interval_total_count":50,"current_interval_usage_count":25,"remains_time":1000}]}`)

	c := NewCollector()
	snapshot, err := c.Collect(context.Background(), now, time.UTC)
	if err != nil {
		t.Fatalf("Collect error: %v", err)
	}
	if snapshot.Status != usage.ProviderStatusOK {
		t.Fatalf("expected ok, got %q", snapshot.Status)
	}
	if !strings.Contains(*snapshot.Windows[0].RawExcerpt, "MiniMax-M2.5") {
		t.Fatalf("expected raw excerpt model name, got %v", snapshot.Windows[0].RawExcerpt)
	}
}

func TestCollectMissingGroupIDHintOn403(t *testing.T) {
	now := time.Date(2026, 2, 18, 10, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	defer srv.Close()

	t.Setenv("MINIMAX_API_KEY", "t123")
	t.Setenv("MINIMAX_GROUP_ID", "")

	c := NewCollector()
	c.url = srv.URL

	snapshot, err := c.Collect(context.Background(), now, time.UTC)
	if err != nil {
		t.Fatalf("Collect error: %v", err)
	}
	if snapshot.Status != usage.ProviderStatusUnknown {
		t.Fatalf("expected unknown, got %q", snapshot.Status)
	}
	if snapshot.Windows[0].Reason == nil || !strings.Contains(*snapshot.Windows[0].Reason, "MINIMAX_GROUP_ID") {
		t.Fatalf("expected group id hint, got %v", snapshot.Windows[0].Reason)
	}
}

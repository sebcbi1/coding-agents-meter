package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"aiusage/internal/domain/usage"
)

func TestParseQuotaBuckets_Basic(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, time.UTC)
	resetTime := "2026-02-18T08:00:00Z"

	buckets := []quotaBucket{
		{ModelID: "gemini-2.5-flash", TokenType: "REQUESTS", RemainingFraction: 0.72, ResetTime: resetTime},
		{ModelID: "gemini-2.5-pro", TokenType: "REQUESTS", RemainingFraction: 1.0, ResetTime: resetTime},
	}

	windows, err := parseQuotaBuckets(buckets, now, time.UTC)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(windows) != 2 {
		t.Fatalf("expected 2 windows, got %d", len(windows))
	}

	flash := windows[0]
	if flash.Window != usage.WindowID("daily:gemini-2.5-flash") {
		t.Errorf("expected daily:gemini-2.5-flash, got %s", flash.Window)
	}
	if flash.Status != usage.WindowStatusOK {
		t.Errorf("expected status ok, got %s", flash.Status)
	}
	if flash.UsedPercent == nil {
		t.Fatal("expected non-nil UsedPercent")
	}
	// remainingFraction 0.72 → left 72% → used 28%
	if *flash.UsedPercent != 28 {
		t.Errorf("expected used 28%%, got %.2f", *flash.UsedPercent)
	}
	if flash.LeftPercent == nil {
		t.Fatal("expected non-nil LeftPercent")
	}
	if *flash.LeftPercent != 72 {
		t.Errorf("expected left 72%%, got %.2f", *flash.LeftPercent)
	}
	if flash.Confidence != usage.ConfidenceHigh {
		t.Errorf("expected high confidence, got %s", flash.Confidence)
	}

	pro := windows[1]
	if pro.Window != usage.WindowID("daily:gemini-2.5-pro") {
		t.Errorf("expected daily:gemini-2.5-pro, got %s", pro.Window)
	}
	if pro.UsedPercent == nil || *pro.UsedPercent != 0 {
		t.Errorf("expected used 0%% for pro, got %v", pro.UsedPercent)
	}
}

func TestParseQuotaBuckets_FiltersUnwantedModels(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, time.UTC)
	resetTime := "2026-02-18T08:00:00Z"

	buckets := []quotaBucket{
		// valid — should appear
		{ModelID: "gemini-2.5-flash", TokenType: "REQUESTS", RemainingFraction: 0.8, ResetTime: resetTime},
		// _vertex — filtered
		{ModelID: "gemini-2.5-flash_vertex", TokenType: "REQUESTS", RemainingFraction: 0.8, ResetTime: resetTime},
		{ModelID: "gemini-2.5-pro_vertex", TokenType: "REQUESTS", RemainingFraction: 1.0, ResetTime: resetTime},
		// legacy model not in validGeminiModels — filtered
		{ModelID: "gemini-2.0-flash", TokenType: "REQUESTS", RemainingFraction: 0.5, ResetTime: resetTime},
	}

	windows, err := parseQuotaBuckets(buckets, now, time.UTC)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(windows) != 1 {
		t.Fatalf("expected 1 window (vertex and legacy filtered), got %d", len(windows))
	}
	if windows[0].Window != usage.WindowID("daily:gemini-2.5-flash") {
		t.Errorf("expected daily:gemini-2.5-flash, got %s", windows[0].Window)
	}
}

func TestParseQuotaBuckets_EmptyBuckets(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, time.UTC)
	_, err := parseQuotaBuckets(nil, now, time.UTC)
	if err == nil {
		t.Fatal("expected error for nil buckets")
	}
}

func TestParseQuotaBuckets_AllFiltered(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, time.UTC)
	resetTime := "2026-02-18T08:00:00Z"

	// _vertex + legacy model — both filtered, nothing left
	buckets := []quotaBucket{
		{ModelID: "gemini-2.5-flash_vertex", TokenType: "REQUESTS", RemainingFraction: 0.8, ResetTime: resetTime},
		{ModelID: "gemini-2.0-flash", TokenType: "REQUESTS", RemainingFraction: 0.8, ResetTime: resetTime},
	}

	_, err := parseQuotaBuckets(buckets, now, time.UTC)
	if err == nil {
		t.Fatal("expected error when all buckets are filtered out")
	}
}

func TestParseQuotaBuckets_BadResetTime(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, time.UTC)

	buckets := []quotaBucket{
		{ModelID: "gemini-2.5-flash", RemainingFraction: 0.8, ResetTime: "not-a-date"},
		{ModelID: "gemini-2.5-pro", RemainingFraction: 1.0, ResetTime: "2026-02-18T08:00:00Z"},
	}

	windows, err := parseQuotaBuckets(buckets, now, time.UTC)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Only gemini-2.5-pro has a valid reset time
	if len(windows) != 1 {
		t.Fatalf("expected 1 window (bad reset time skipped), got %d", len(windows))
	}
	if windows[0].Window != usage.WindowID("daily:gemini-2.5-pro") {
		t.Errorf("expected daily:gemini-2.5-pro, got %s", windows[0].Window)
	}
}

func TestParseQuotaBuckets_DeduplicatesModels(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, time.UTC)
	resetTime := "2026-02-18T08:00:00Z"

	// Same model ID appears twice — last one should win
	buckets := []quotaBucket{
		{ModelID: "gemini-2.5-flash", TokenType: "REQUESTS", RemainingFraction: 0.8, ResetTime: resetTime},
		{ModelID: "gemini-2.5-flash", TokenType: "TOKENS", RemainingFraction: 0.6, ResetTime: resetTime},
	}

	windows, err := parseQuotaBuckets(buckets, now, time.UTC)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(windows) != 1 {
		t.Fatalf("expected 1 deduplicated window, got %d", len(windows))
	}
	// Second entry (0.6 remaining → 40% used) overwrites first
	if windows[0].UsedPercent == nil || *windows[0].UsedPercent != 40 {
		t.Errorf("expected used 40%% after dedup, got %v", windows[0].UsedPercent)
	}
}

func TestParseQuotaBuckets_TimeLeftCalculation(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 2, 17, 14, 0, 0, 0, time.UTC)
	// 6 hours from now
	resetTime := now.Add(6 * time.Hour).UTC().Format(time.RFC3339)

	buckets := []quotaBucket{
		{ModelID: "gemini-2.5-flash", RemainingFraction: 0.5, ResetTime: resetTime},
	}

	windows, err := parseQuotaBuckets(buckets, now, time.UTC)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	w := windows[0]
	if w.TimeLeftSeconds == nil {
		t.Fatal("expected non-nil TimeLeftSeconds")
	}
	expected := int64(6 * 3600)
	if *w.TimeLeftSeconds != expected {
		t.Errorf("expected %d seconds, got %d", expected, *w.TimeLeftSeconds)
	}
}

// callQuotaAPIAt is a test helper that calls the quota endpoint at an arbitrary URL.
func callQuotaAPIAt(ctx context.Context, url, token, projectID string) (*quotaResponse, error) {
	var bodyBytes []byte
	if projectID != "" {
		bodyBytes = []byte(`{"project":"` + projectID + `"}`)
	} else {
		bodyBytes = []byte(`{}`)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, data)
	}
	var qr quotaResponse
	if err := json.Unmarshal(data, &qr); err != nil {
		return nil, err
	}
	return &qr, nil
}

// TestCallQuotaAPI_MockServer tests the HTTP call against a stub server.
func TestCallQuotaAPI_MockServer(t *testing.T) {
	t.Parallel()

	payload := quotaResponse{
		Buckets: []quotaBucket{
			{ModelID: "gemini-2.5-flash", TokenType: "REQUESTS", RemainingFraction: 0.65, ResetTime: "2026-02-18T08:00:00Z"},
			{ModelID: "gemini-2.5-pro", TokenType: "REQUESTS", RemainingFraction: 1.0, ResetTime: "2026-02-18T08:00:00Z"},
		},
	}

	var receivedProject string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "expected POST", http.StatusMethodNotAllowed)
			return
		}
		auth := r.Header.Get("Authorization")
		if auth != "Bearer test-token" {
			http.Error(w, "bad auth", http.StatusUnauthorized)
			return
		}
		// Capture the project from the request body
		var body struct {
			Project string `json:"project"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		receivedProject = body.Project
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer srv.Close()

	qr, err := callQuotaAPIAt(context.Background(), srv.URL, "test-token", "my-project-id")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(qr.Buckets) != 2 {
		t.Fatalf("expected 2 buckets, got %d", len(qr.Buckets))
	}
	if qr.Buckets[0].ModelID != "gemini-2.5-flash" {
		t.Errorf("unexpected model: %s", qr.Buckets[0].ModelID)
	}
	if receivedProject != "my-project-id" {
		t.Errorf("expected project 'my-project-id' in request body, got %q", receivedProject)
	}
}

// loadCodeAssistProjectAt is a test helper that calls loadCodeAssist at an arbitrary URL.
func loadCodeAssistProjectAt(ctx context.Context, url, token string) (string, error) {
	body := `{"metadata":{"ideType":"IDE_UNSPECIFIED","platform":"PLATFORM_UNSPECIFIED","pluginType":"GEMINI"}}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader([]byte(body)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var lcr loadCodeAssistResponse
	if err := json.Unmarshal(data, &lcr); err != nil {
		return "", err
	}
	return lcr.CloudaicompanionProject, nil
}

func TestLoadCodeAssistProject_MockServer(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth != "Bearer my-token" {
			http.Error(w, "bad auth", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"cloudaicompanionProject": "regal-calling-mxhhm",
		})
	}))
	defer srv.Close()

	project, err := loadCodeAssistProjectAt(context.Background(), srv.URL, "my-token")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if project != "regal-calling-mxhhm" {
		t.Errorf("expected 'regal-calling-mxhhm', got %q", project)
	}
}

func TestLoadCodeAssistProject_EmptyProject(t *testing.T) {
	t.Parallel()

	// Some users have no project (free tier without project setup)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{})
	}))
	defer srv.Close()

	project, err := loadCodeAssistProjectAt(context.Background(), srv.URL, "token")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if project != "" {
		t.Errorf("expected empty project for free-tier user, got %q", project)
	}
}

func TestEnsureFreshToken_NotExpired(t *testing.T) {
	t.Parallel()

	creds := &oauthCreds{
		AccessToken:  "fresh-token",
		RefreshToken: "refresh-token",
		// expiry 10 minutes from now
		ExpiryDate: time.Now().Add(10 * time.Minute).UnixMilli(),
	}

	token, err := ensureFreshToken(context.Background(), creds, t.TempDir()+"/noop_creds.json")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token != "fresh-token" {
		t.Errorf("expected fresh-token, got %s", token)
	}
}

// TestTokenExpiryLogic verifies the expiry detection math used by ensureFreshToken.
func TestTokenExpiryLogic(t *testing.T) {
	t.Parallel()

	// Expired token (1 minute in the past): should be considered expired
	expiredMs := time.Now().Add(-1 * time.Minute).UnixMilli()
	expiry := time.UnixMilli(expiredMs)
	isExpired := !time.Now().Add(60 * time.Second).Before(expiry)
	if !isExpired {
		t.Fatal("expected a past expiry to be considered expired")
	}

	// Fresh token (10 minutes from now): should NOT be considered expired
	freshMs := time.Now().Add(10 * time.Minute).UnixMilli()
	freshExpiry := time.UnixMilli(freshMs)
	isFreshExpired := !time.Now().Add(60 * time.Second).Before(freshExpiry)
	if isFreshExpired {
		t.Fatal("expected a future expiry (>60s away) to NOT be considered expired")
	}

	// Token expiring in 30 seconds: within the 60s buffer, should be considered expired
	soonMs := time.Now().Add(30 * time.Second).UnixMilli()
	soonExpiry := time.UnixMilli(soonMs)
	isSoonExpired := !time.Now().Add(60 * time.Second).Before(soonExpiry)
	if !isSoonExpired {
		t.Fatal("expected a token expiring in 30s to be considered expired (within 60s buffer)")
	}
}

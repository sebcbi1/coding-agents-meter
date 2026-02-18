package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"aiusage/internal/domain/usage"
)

const (
	codeAssistBaseURL = "https://cloudcode-pa.googleapis.com/v1internal"
	tokenURL          = "https://oauth2.googleapis.com/token"
	oauthCredsPath    = ".gemini/oauth_creds.json"
)

// oauthCreds mirrors the structure of ~/.gemini/oauth_creds.json.
type oauthCreds struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiryDate   int64  `json:"expiry_date"` // Unix milliseconds
	Scope        string `json:"scope"`
	IDToken      string `json:"id_token,omitempty"`
}

// loadCodeAssistResponse is the response from the :loadCodeAssist endpoint.
// We only need the cloudaicompanionProject field.
type loadCodeAssistResponse struct {
	CloudaicompanionProject string `json:"cloudaicompanionProject"`
}

// quotaResponse is the top-level response from the retrieveUserQuota API.
type quotaResponse struct {
	Buckets []quotaBucket `json:"buckets"`
}

// quotaBucket represents a single quota bucket for a model.
type quotaBucket struct {
	ModelID           string  `json:"modelId"`
	TokenType         string  `json:"tokenType"`
	RemainingFraction float64 `json:"remainingFraction"`
	ResetTime         string  `json:"resetTime"` // RFC3339
}

// tokenRefreshResponse is the response from Google's token refresh endpoint.
type tokenRefreshResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"` // seconds
	TokenType   string `json:"token_type"`
}

// CollectViaAPI reads the OAuth creds from ~/.gemini/oauth_creds.json,
// refreshes the token if expired, discovers the user's cloudaicompanionProject
// via loadCodeAssist, then calls retrieveUserQuota with the project context.
// It returns (windows, error). On error, the caller should fall back to TUI.
func CollectViaAPI(ctx context.Context, now time.Time, loc *time.Location) ([]usage.UsageWindow, error) {
	credsFile, err := resolveCredsPath()
	if err != nil {
		return nil, fmt.Errorf("oauth creds path: %w", err)
	}

	creds, err := readOAuthCreds(credsFile)
	if err != nil {
		return nil, fmt.Errorf("read oauth creds: %w", err)
	}

	token, err := ensureFreshToken(ctx, creds, credsFile)
	if err != nil {
		return nil, fmt.Errorf("ensure fresh token: %w", err)
	}

	// Discover the user's cloudaicompanionProject via loadCodeAssist.
	// This is required to get accurate quota data; without it the API returns
	// a stale/generic free-tier response with all buckets at 100%.
	projectID, err := loadCodeAssistProject(ctx, token)
	if err != nil {
		return nil, fmt.Errorf("load code assist project: %w", err)
	}

	resp, err := callQuotaAPI(ctx, token, projectID)
	if err != nil {
		return nil, fmt.Errorf("quota API call: %w", err)
	}

	return parseQuotaBuckets(resp.Buckets, now, loc)
}

// resolveCredsPath returns the absolute path to oauth_creds.json.
func resolveCredsPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, oauthCredsPath), nil
}

// readOAuthCreds reads and parses the OAuth credentials file.
func readOAuthCreds(path string) (*oauthCreds, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("oauth_creds.json not found (run `gemini` to authenticate)")
		}
		return nil, err
	}

	var creds oauthCreds
	if err := json.Unmarshal(data, &creds); err != nil {
		return nil, fmt.Errorf("parse oauth_creds.json: %w", err)
	}

	if creds.AccessToken == "" {
		return nil, fmt.Errorf("oauth_creds.json has no access_token")
	}
	if creds.RefreshToken == "" {
		return nil, fmt.Errorf("oauth_creds.json has no refresh_token")
	}

	return &creds, nil
}

// ensureFreshToken returns a valid access token, refreshing if needed.
// expiryDate in the JSON is Unix milliseconds. We refresh if within 60s of expiry.
func ensureFreshToken(ctx context.Context, creds *oauthCreds, credsFile string) (string, error) {
	if creds.ExpiryDate > 0 {
		expiryTime := time.UnixMilli(creds.ExpiryDate)
		// Consider expired if within 60 seconds of expiry
		if time.Now().Add(60 * time.Second).Before(expiryTime) {
			return creds.AccessToken, nil
		}
	}

	// Token is expired (or expiry unknown) — refresh it
	newToken, expiresIn, err := refreshAccessToken(ctx, creds.RefreshToken)
	if err != nil {
		return "", fmt.Errorf("token refresh failed: %w", err)
	}

	// Write updated token back to the creds file
	creds.AccessToken = newToken
	creds.ExpiryDate = time.Now().Add(time.Duration(expiresIn) * time.Second).UnixMilli()
	if writeErr := writeOAuthCreds(credsFile, creds); writeErr != nil {
		// Non-fatal: proceed with the new token even if we can't cache it
		_ = writeErr
	}

	return newToken, nil
}

// refreshAccessToken exchanges a refresh token for a new access token.
// Google OAuth requires a client_id. The Gemini CLI uses a public client_id
// embedded in its open-source distribution.
func refreshAccessToken(ctx context.Context, refreshToken string) (accessToken string, expiresIn int, err error) {
	// The Gemini CLI client_id (public, from the open-source CLI codebase)
	const clientID = "681255809395-oo5ppqamhbqglhom9drnpjbkn8po7qlb.apps.googleusercontent.com"

	body := fmt.Sprintf(
		"grant_type=refresh_token&refresh_token=%s&client_id=%s",
		refreshToken, clientID,
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(body))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return "", 0, err
	}

	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("token refresh HTTP %d: %s", resp.StatusCode, string(data))
	}

	var tr tokenRefreshResponse
	if err := json.Unmarshal(data, &tr); err != nil {
		return "", 0, fmt.Errorf("parse token refresh response: %w", err)
	}
	if tr.AccessToken == "" {
		return "", 0, fmt.Errorf("token refresh returned empty access_token")
	}

	return tr.AccessToken, tr.ExpiresIn, nil
}

// writeOAuthCreds writes the updated creds back to disk.
func writeOAuthCreds(path string, creds *oauthCreds) error {
	data, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

// loadCodeAssistProject calls :loadCodeAssist to discover the user's
// cloudaicompanionProject ID. This is the same call the Gemini CLI makes
// during session initialization. The project ID is required to get accurate
// per-account quota data from retrieveUserQuota.
func loadCodeAssistProject(ctx context.Context, token string) (string, error) {
	body := `{"metadata":{"ideType":"IDE_UNSPECIFIED","platform":"PLATFORM_UNSPECIFIED","pluginType":"GEMINI"}}`

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		codeAssistBaseURL+":loadCodeAssist",
		bytes.NewReader([]byte(body)),
	)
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

	data, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024))
	if err != nil {
		return "", err
	}

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", fmt.Errorf("loadCodeAssist auth error (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("loadCodeAssist HTTP %d: %s", resp.StatusCode, string(data))
	}

	var lcr loadCodeAssistResponse
	if err := json.Unmarshal(data, &lcr); err != nil {
		return "", fmt.Errorf("parse loadCodeAssist response: %w", err)
	}

	// cloudaicompanionProject may be empty for users not yet onboarded
	return lcr.CloudaicompanionProject, nil
}

// callQuotaAPI POSTs to the Gemini quota endpoint and returns the parsed response.
// projectID may be empty for free-tier users; passing it when non-empty returns
// accurate per-account usage instead of a generic cached response.
func callQuotaAPI(ctx context.Context, token, projectID string) (*quotaResponse, error) {
	var bodyBytes []byte
	if projectID != "" {
		bodyBytes = []byte(`{"project":"` + projectID + `"}`)
	} else {
		bodyBytes = []byte(`{}`)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		codeAssistBaseURL+":retrieveUserQuota",
		bytes.NewReader(bodyBytes),
	)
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

	data, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return nil, err
	}

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("quota API auth error (HTTP %d): token may be invalid", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("quota API HTTP %d: %s", resp.StatusCode, string(data))
	}

	var qr quotaResponse
	if err := json.Unmarshal(data, &qr); err != nil {
		return nil, fmt.Errorf("parse quota response: %w", err)
	}

	return &qr, nil
}

// validGeminiModels is the set of model IDs the Gemini CLI displays in its
// /stats session panel (sourced from VALID_GEMINI_MODELS in gemini-cli-core).
// The API returns additional legacy/routing buckets (e.g. gemini-2.0-flash)
// that the CLI intentionally hides; we apply the same filter here.
var validGeminiModels = map[string]bool{
	"gemini-2.5-pro":         true,
	"gemini-2.5-flash":       true,
	"gemini-2.5-flash-lite":  true,
	"gemini-3-pro-preview":   true,
	"gemini-3-flash-preview": true,
}

// parseQuotaBuckets converts API bucket data into UsageWindow values.
// Filters out _vertex variants and models not shown by the Gemini CLI.
// Converts remainingFraction → used_percent.
func parseQuotaBuckets(buckets []quotaBucket, now time.Time, loc *time.Location) ([]usage.UsageWindow, error) {
	if len(buckets) == 0 {
		return nil, fmt.Errorf("quota API returned no buckets")
	}

	windowsByModel := make(map[string]usage.UsageWindow, len(buckets))
	modelOrder := make([]string, 0, len(buckets))

	for _, b := range buckets {
		// Skip internal vertex routing variants
		if strings.HasSuffix(b.ModelID, "_vertex") {
			continue
		}
		// Skip legacy/unlisted models not shown by the Gemini CLI
		if !validGeminiModels[b.ModelID] {
			continue
		}

		modelID := b.ModelID
		if modelID == "" {
			continue
		}

		resetAt, err := time.Parse(time.RFC3339, b.ResetTime)
		if err != nil {
			continue
		}
		resetAt = resetAt.In(loc)

		// remainingFraction is the fraction left (0.0–1.0), convert to left percent
		leftPercent := b.RemainingFraction * 100.0

		window, err := usage.KnownWindowFromLeft(
			usage.WindowID("daily:"+modelID),
			leftPercent,
			resetAt,
			now,
			usage.SourceCLIStatus,
			usage.ConfidenceHigh, // API data is more reliable than TUI scraping
		)
		if err != nil {
			continue
		}

		excerpt := fmt.Sprintf("%s | %.1f%% remaining (resets %s)", modelID, leftPercent, b.ResetTime)
		window.RawExcerpt = usage.StringPtr(excerpt)

		if _, exists := windowsByModel[modelID]; !exists {
			modelOrder = append(modelOrder, modelID)
		}
		windowsByModel[modelID] = window
	}

	if len(windowsByModel) == 0 {
		return nil, fmt.Errorf("no usable quota buckets after filtering")
	}

	windows := make([]usage.UsageWindow, 0, len(modelOrder))
	for _, modelID := range modelOrder {
		windows = append(windows, windowsByModel[modelID])
	}

	return windows, nil
}

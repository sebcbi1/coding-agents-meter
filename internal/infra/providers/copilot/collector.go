package copilot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"aiusage/internal/domain/usage"
	"aiusage/internal/infra/runner"
)

const (
	userJSONEnvKey = "CODING_AGENTS_METER_COPILOT_USER_JSON"
	defaultUserURL = "https://api.github.com/copilot_internal/user"
)

type httpClient interface {
	Do(req *http.Request) (*http.Response, error)
}

type Collector struct {
	runner     runner.CommandRunner
	httpClient httpClient
	userURL    string
}

type userInfoResponse struct {
	QuotaResetDate string `json:"quota_reset_date"`
	QuotaSnapshots struct {
		PremiumInteractions quotaSnapshot `json:"premium_interactions"`
	} `json:"quota_snapshots"`
}

type quotaSnapshot struct {
	Entitlement      float64 `json:"entitlement"`
	Remaining        float64 `json:"remaining"`
	PercentRemaining float64 `json:"percent_remaining"`
	OverageCount     float64 `json:"overage_count"`
	OveragePermitted bool    `json:"overage_permitted"`
	Unlimited        bool    `json:"unlimited"`
}

func NewCollector() *Collector {
	return &Collector{
		runner:     runner.OSCommandRunner{},
		httpClient: http.DefaultClient,
		userURL:    defaultUserURL,
	}
}

func (c *Collector) ID() string {
	return "copilot"
}

func (c *Collector) Collect(ctx context.Context, now time.Time, loc *time.Location) (usage.ProviderSnapshot, error) {
	if c.httpClient == nil {
		return usage.ProviderSnapshot{}, usage.NewDomainError(usage.ErrorKindCommand, "http client is required")
	}

	rawJSON := strings.TrimSpace(os.Getenv(userJSONEnvKey))
	reason := ""

	if rawJSON == "" {
		token, tokenErr := c.resolveGitHubToken(ctx)
		if tokenErr != nil {
			reason = tokenErr.Error()
		} else {
			body, fetchErr := c.fetchUserInfo(ctx, token)
			if fetchErr != nil {
				reason = fetchErr.Error()
			} else {
				rawJSON = body
			}
		}
	}

	if rawJSON != "" {
		windows, parseErr := parseUserInfo(rawJSON, now, loc)
		if parseErr == nil {
			return usage.ProviderSnapshot{ID: c.ID(), Status: usage.ProviderStatusOK, Windows: windows}, nil
		}
		reason = parseErr.Error()
	}

	if strings.TrimSpace(reason) == "" {
		reason = "unable to read Copilot premium usage"
	}

	return usage.ProviderSnapshot{
		ID:     c.ID(),
		Status: usage.ProviderStatusUnknown,
		Windows: []usage.UsageWindow{
			usage.UnknownWindow(usage.WindowPremiumMonthly, reason),
		},
	}, nil
}

func (c *Collector) resolveGitHubToken(ctx context.Context) (string, error) {
	for _, key := range []string{"GH_TOKEN", "GITHUB_TOKEN"} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value, nil
		}
	}

	if c.runner == nil {
		return "", fmt.Errorf("missing GH_TOKEN/GITHUB_TOKEN and command runner")
	}

	output, err := c.runner.Run(ctx, "gh", "auth", "token")
	if err != nil {
		return "", fmt.Errorf("no GitHub token found (set GH_TOKEN or run `gh auth login`): %w", err)
	}

	token := strings.TrimSpace(output)
	if token == "" {
		return "", fmt.Errorf("no GitHub token found (empty `gh auth token` output)")
	}

	return token, nil
}

func (c *Collector) fetchUserInfo(ctx context.Context, token string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.userURL, nil)
	if err != nil {
		return "", err
	}

	req.Header.Set("Authorization", "token "+token)
	req.Header.Set("X-GitHub-Api-Version", "2025-04-01")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if err != nil {
		return "", err
	}

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", fmt.Errorf("GitHub auth failed (HTTP %d)", resp.StatusCode)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Copilot user endpoint HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}

	return string(data), nil
}

func parseUserInfo(rawJSON string, now time.Time, loc *time.Location) ([]usage.UsageWindow, error) {
	var payload userInfoResponse
	if err := json.Unmarshal([]byte(rawJSON), &payload); err != nil {
		return nil, fmt.Errorf("invalid Copilot user JSON: %w", err)
	}

	snapshot := payload.QuotaSnapshots.PremiumInteractions

	leftPercent, err := inferLeftPercent(snapshot)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(payload.QuotaResetDate) == "" {
		return nil, fmt.Errorf("missing quota_reset_date in Copilot user payload")
	}

	resetAt, err := parseResetAt(payload.QuotaResetDate, loc)
	if err != nil {
		return nil, fmt.Errorf("invalid quota_reset_date %q: %w", payload.QuotaResetDate, err)
	}

	window, err := usage.KnownWindowFromLeft(
		usage.WindowPremiumMonthly,
		leftPercent,
		resetAt,
		now,
		usage.SourceCLIStatus,
		usage.ConfidenceHigh,
	)
	if err != nil {
		return nil, err
	}

	window.RawExcerpt = usage.StringPtr(buildRawExcerpt(snapshot, payload.QuotaResetDate, leftPercent))

	return []usage.UsageWindow{window}, nil
}

func inferLeftPercent(snapshot quotaSnapshot) (float64, error) {
	if snapshot.Unlimited {
		return 100, nil
	}

	if snapshot.PercentRemaining > 0 {
		return snapshot.PercentRemaining, nil
	}

	if snapshot.PercentRemaining == 0 && snapshot.Entitlement > 0 {
		if snapshot.Remaining == 0 {
			return 0, nil
		}
	}

	if snapshot.Entitlement > 0 {
		return (snapshot.Remaining / snapshot.Entitlement) * 100, nil
	}

	if snapshot.PercentRemaining == 0 && snapshot.Remaining == 0 {
		return 0, nil
	}

	return 0, fmt.Errorf("missing premium_interactions percent/entitlement fields")
}

func parseResetAt(value string, loc *time.Location) (time.Time, error) {
	layouts := []string{time.RFC3339Nano, time.RFC3339, "2006-01-02"}
	var parseErr error

	for _, layout := range layouts {
		if layout == "2006-01-02" {
			t, err := time.ParseInLocation(layout, value, loc)
			if err == nil {
				return t, nil
			}
			parseErr = err
			continue
		}

		t, err := time.Parse(layout, value)
		if err == nil {
			return t.In(loc), nil
		}
		parseErr = err
	}

	if parseErr == nil {
		parseErr = fmt.Errorf("unsupported time format")
	}

	return time.Time{}, parseErr
}

func buildRawExcerpt(snapshot quotaSnapshot, resetDate string, leftPercent float64) string {
	entitlement := trimFloat(snapshot.Entitlement)
	remaining := trimFloat(snapshot.Remaining)
	overage := trimFloat(snapshot.OverageCount)

	parts := []string{
		"premium interactions",
		remaining + "/" + entitlement + " remaining",
		fmt.Sprintf("%.1f%% left", leftPercent),
		"resets " + resetDate,
	}

	if snapshot.Unlimited {
		parts = append(parts, "unlimited")
	}
	if snapshot.OveragePermitted {
		parts = append(parts, "overage allowed")
	}
	if snapshot.OverageCount > 0 {
		parts = append(parts, "overage used "+overage)
	}

	return strings.Join(parts, " | ")
}

func trimFloat(v float64) string {
	if v == float64(int64(v)) {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', 1, 64)
}

package minimax

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"aiusage/internal/domain/usage"
)

const (
	remainsEnvKey = "CODING_AGENTS_METER_MINIMAX_REMAINS_JSON"
	defaultURL    = "https://www.minimax.io/v1/api/openplatform/coding_plan/remains"
)

type Collector struct {
	httpClient *http.Client
	url        string
}

type remainsResponse struct {
	BaseResp struct {
		StatusCode int    `json:"status_code"`
		StatusMsg  string `json:"status_msg"`
	} `json:"base_resp"`
	ModelRemains []modelRemain `json:"model_remains"`
}

type modelRemain struct {
	ModelName                 string  `json:"model_name"`
	CurrentIntervalTotalCount float64 `json:"current_interval_total_count"`
	CurrentIntervalUsageCount float64 `json:"current_interval_usage_count"` // actually remaining count
	RemainsTime               int64   `json:"remains_time"`                 // ms
	EndTime                   any     `json:"end_time"`
}

func NewCollector() *Collector {
	return &Collector{httpClient: http.DefaultClient, url: defaultURL}
}

func (c *Collector) ID() string { return "minimax" }

func (c *Collector) Collect(ctx context.Context, now time.Time, loc *time.Location) (usage.ProviderSnapshot, error) {
	if c.httpClient == nil {
		return usage.ProviderSnapshot{}, usage.NewDomainError(usage.ErrorKindCommand, "http client is required")
	}

	raw := strings.TrimSpace(os.Getenv(remainsEnvKey))
	reason := ""

	if raw == "" {
		token := strings.TrimSpace(firstNonEmptyEnv("MINIMAX_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY"))
		if token == "" {
			reason = "missing MINIMAX_API_KEY (or ANTHROPIC_AUTH_TOKEN)"
		} else {
			groupID := strings.TrimSpace(firstNonEmptyEnv("MINIMAX_GROUP_ID", "GROUP_ID"))
			body, err := c.fetchRemains(ctx, token, groupID)
			if err != nil {
				reason = err.Error()
			} else {
				raw = body
			}
		}
	}

	if raw != "" {
		windows, err := parseRemainsJSON(raw, now, loc)
		if err == nil {
			return usage.ProviderSnapshot{ID: c.ID(), Status: usage.ProviderStatusOK, Windows: windows}, nil
		}
		reason = err.Error()
	}

	if strings.TrimSpace(reason) == "" {
		reason = "unable to read MiniMax coding plan remains"
	}

	return usage.ProviderSnapshot{
		ID:     c.ID(),
		Status: usage.ProviderStatusUnknown,
		Windows: []usage.UsageWindow{
			usage.UnknownWindow(usage.WindowRolling5H, reason),
		},
	}, nil
}

func (c *Collector) fetchRemains(ctx context.Context, token, groupID string) (string, error) {
	endpoints := c.endpointCandidates()
	var lastErr error

	for _, base := range endpoints {
		u, err := url.Parse(base)
		if err != nil {
			lastErr = err
			continue
		}
		if groupID != "" {
			q := u.Query()
			q.Set("GroupId", groupID)
			u.RawQuery = q.Encode()
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}

		if resp.StatusCode == http.StatusOK {
			return string(body), nil
		}

		if resp.StatusCode == http.StatusUnauthorized {
			return "", fmt.Errorf("MiniMax auth failed (HTTP 401): invalid token")
		}

		if resp.StatusCode == http.StatusForbidden {
			if groupID == "" {
				return "", fmt.Errorf("MiniMax auth failed (HTTP 403): set MINIMAX_GROUP_ID for coding_plan/remains")
			}
			lastErr = fmt.Errorf("MiniMax auth failed (HTTP 403) at %s", base)
			continue
		}

		lastErr = fmt.Errorf("MiniMax remains endpoint HTTP %d at %s: %s", resp.StatusCode, base, strings.TrimSpace(string(body)))
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("MiniMax remains request failed")
	}

	return "", lastErr
}

func (c *Collector) endpointCandidates() []string {
	if custom := strings.TrimSpace(os.Getenv("MINIMAX_REMAINS_URL")); custom != "" {
		return []string{custom}
	}

	if strings.TrimSpace(c.url) != "" {
		return []string{
			strings.TrimSpace(c.url),
			"https://platform.minimax.io/v1/api/openplatform/coding_plan/remains",
			"https://www.minimaxi.com/v1/api/openplatform/coding_plan/remains",
		}
	}

	return []string{
		defaultURL,
		"https://platform.minimax.io/v1/api/openplatform/coding_plan/remains",
		"https://www.minimaxi.com/v1/api/openplatform/coding_plan/remains",
	}
}

func parseRemainsJSON(raw string, now time.Time, loc *time.Location) ([]usage.UsageWindow, error) {
	var payload remainsResponse
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return nil, fmt.Errorf("invalid MiniMax remains JSON: %w", err)
	}

	if payload.BaseResp.StatusCode != 0 {
		msg := strings.TrimSpace(payload.BaseResp.StatusMsg)
		if msg == "" {
			msg = "request rejected"
		}
		return nil, fmt.Errorf("MiniMax API error %d: %s", payload.BaseResp.StatusCode, msg)
	}

	if len(payload.ModelRemains) == 0 {
		return nil, fmt.Errorf("MiniMax remains payload missing model_remains")
	}

	item := payload.ModelRemains[0]
	total := item.CurrentIntervalTotalCount
	remaining := item.CurrentIntervalUsageCount
	if total <= 0 {
		return nil, fmt.Errorf("MiniMax remains payload has non-positive current_interval_total_count")
	}

	left := (remaining / total) * 100
	resetAt := now
	if t := parseEndTime(item.EndTime, loc); !t.IsZero() {
		resetAt = t
	}
	if resetAt.Equal(now) && item.RemainsTime > 0 {
		resetAt = now.Add(time.Duration(item.RemainsTime) * time.Millisecond)
	}

	window, err := usage.KnownWindowFromLeft(usage.WindowRolling5H, left, resetAt, now, usage.SourceCLIStatus, usage.ConfidenceHigh)
	if err != nil {
		return nil, err
	}
	window.RawExcerpt = usage.StringPtr(fmt.Sprintf("%s | %.0f/%.0f remaining | resets %s", item.ModelName, remaining, total, endTimeText(item.EndTime)))

	return []usage.UsageWindow{window}, nil
}

func parseEndTime(value any, loc *time.Location) time.Time {
	switch v := value.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return time.Time{}
		}
		t, err := parseAnyTime(v, loc)
		if err != nil {
			return time.Time{}
		}
		return t
	case float64:
		if v <= 0 {
			return time.Time{}
		}
		if v > 1e12 {
			return time.UnixMilli(int64(v)).In(loc)
		}
		return time.Unix(int64(v), 0).In(loc)
	case int64:
		if v <= 0 {
			return time.Time{}
		}
		if v > 1e12 {
			return time.UnixMilli(v).In(loc)
		}
		return time.Unix(v, 0).In(loc)
	default:
		return time.Time{}
	}
}

func endTimeText(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case float64:
		if v == float64(int64(v)) {
			return fmt.Sprintf("%d", int64(v))
		}
		return fmt.Sprintf("%.3f", v)
	case int64:
		return fmt.Sprintf("%d", v)
	default:
		return ""
	}
}

func parseAnyTime(value string, loc *time.Location) (time.Time, error) {
	layouts := []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"}
	var lastErr error
	for _, layout := range layouts {
		if layout == "2006-01-02 15:04:05" || layout == "2006-01-02" {
			t, err := time.ParseInLocation(layout, value, loc)
			if err == nil {
				return t, nil
			}
			lastErr = err
			continue
		}
		t, err := time.Parse(layout, value)
		if err == nil {
			return t.In(loc), nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("unsupported time format")
	}
	return time.Time{}, lastErr
}

func firstNonEmptyEnv(keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	return ""
}

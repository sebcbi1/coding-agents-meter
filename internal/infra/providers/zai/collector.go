package zai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"aiusage/internal/domain/usage"
)

const (
	quotaEnvKey = "CODING_AGENTS_METER_ZAI_QUOTA_JSON"
	defaultURL  = "https://api.z.ai/api/monitor/usage/quota/limit"
)

type Collector struct {
	httpClient *http.Client
	url        string
}

type quotaResponse struct {
	Code    int    `json:"code"`
	Msg     string `json:"msg"`
	Success bool   `json:"success"`
	Data    struct {
		Limits []quotaLimit `json:"limits"`
	} `json:"data"`
}

type quotaLimit struct {
	Type          string  `json:"type"`
	Percentage    float64 `json:"percentage"`
	Usage         float64 `json:"usage"`
	CurrentValue  float64 `json:"currentValue"`
	Remaining     float64 `json:"remaining"`
	NextResetTime int64   `json:"nextResetTime"`
}

func NewCollector() *Collector {
	return &Collector{httpClient: http.DefaultClient, url: defaultURL}
}

func (c *Collector) ID() string { return "z-ai" }

func (c *Collector) Collect(ctx context.Context, now time.Time, loc *time.Location) (usage.ProviderSnapshot, error) {
	if c.httpClient == nil {
		return usage.ProviderSnapshot{}, usage.NewDomainError(usage.ErrorKindCommand, "http client is required")
	}

	raw := strings.TrimSpace(os.Getenv(quotaEnvKey))
	reason := ""

	if raw == "" {
		token := strings.TrimSpace(firstNonEmptyEnv("ZAI_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY"))
		if token == "" {
			reason = "missing ZAI_API_KEY (or ANTHROPIC_AUTH_TOKEN)"
		} else {
			body, err := c.fetchQuota(ctx, token)
			if err != nil {
				reason = err.Error()
			} else {
				raw = body
			}
		}
	}

	if raw != "" {
		windows, err := parseQuotaJSON(raw, now, loc)
		if err == nil {
			return usage.ProviderSnapshot{ID: c.ID(), Status: usage.ProviderStatusOK, Windows: windows}, nil
		}
		reason = err.Error()
	}

	if strings.TrimSpace(reason) == "" {
		reason = "unable to read Z.AI quota usage"
	}

	return usage.ProviderSnapshot{
		ID:     c.ID(),
		Status: usage.ProviderStatusUnknown,
		Windows: []usage.UsageWindow{
			usage.UnknownWindow(usage.WindowRolling5H, reason),
			usage.UnknownWindow(usage.WindowPremiumMonthly, reason),
		},
	}, nil
}

func (c *Collector) fetchQuota(ctx context.Context, token string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", authHeader(token))
	req.Header.Set("Accept-Language", "en-US,en")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if err != nil {
		return "", err
	}

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", fmt.Errorf("Z.AI auth failed (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Z.AI quota endpoint HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	return string(body), nil
}

func parseQuotaJSON(raw string, now time.Time, loc *time.Location) ([]usage.UsageWindow, error) {
	var payload quotaResponse
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return nil, fmt.Errorf("invalid Z.AI quota JSON: %w", err)
	}

	// Z.AI may return either code=0 or code=200 with success=true
	if payload.Code != 0 && payload.Code != 200 && !payload.Success {
		msg := strings.TrimSpace(payload.Msg)
		if msg == "" {
			msg = "request rejected"
		}
		return nil, fmt.Errorf("Z.AI API error %d: %s", payload.Code, msg)
	}

	if len(payload.Data.Limits) == 0 {
		return nil, fmt.Errorf("Z.AI quota payload missing limits")
	}

	windows := make([]usage.UsageWindow, 0, 2)
	for _, item := range payload.Data.Limits {
		usedPercent := inferUsedPercent(item)

		var windowID usage.WindowID
		switch item.Type {
		case "TOKENS_LIMIT":
			windowID = usage.WindowRolling5H
		case "TIME_LIMIT":
			windowID = usage.WindowPremiumMonthly
		default:
			continue
		}

		var w usage.UsageWindow
		var err error

		if item.NextResetTime > 0 {
			resetAt := time.UnixMilli(item.NextResetTime).In(loc)
			w, err = usage.KnownWindowFromUsed(
				windowID,
				usedPercent,
				resetAt,
				now,
				usage.SourceCLIStatus,
				usage.ConfidenceHigh,
			)
			if err != nil {
				continue
			}
		} else {
			used, left, convErr := usage.PercentsFromUsed(usedPercent)
			if convErr != nil {
				continue
			}
			w = usage.UsageWindow{
				Window:      windowID,
				UsedPercent: usage.Float64Ptr(used),
				LeftPercent: usage.Float64Ptr(left),
				Status:      usage.WindowStatusOK,
				Source:      usage.SourceCLIStatus,
				Confidence:  usage.ConfidenceHigh,
			}
		}

		w.RawExcerpt = usage.StringPtr(fmt.Sprintf("%s | %.1f%% used | %.0f/%.0f", item.Type, usedPercent, item.CurrentValue, item.Usage))
		windows = append(windows, w)
	}

	if len(windows) == 0 {
		return nil, fmt.Errorf("Z.AI quota payload had no known limit types")
	}

	return windows, nil
}

func inferUsedPercent(item quotaLimit) float64 {
	if item.Percentage > 0 || (item.Percentage == 0 && item.Usage > 0 && item.CurrentValue == 0) {
		return item.Percentage
	}
	if item.Usage > 0 {
		return (item.CurrentValue / item.Usage) * 100
	}
	return 0
}

func authHeader(token string) string {
	if strings.HasPrefix(strings.ToLower(token), "bearer ") {
		return token
	}
	return "Bearer " + token
}

func firstNonEmptyEnv(keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	return ""
}

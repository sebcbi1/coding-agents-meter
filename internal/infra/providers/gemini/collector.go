package gemini

import (
	"context"
	"os"
	"strings"
	"time"

	"aiusage/internal/domain/usage"
	"aiusage/internal/infra/runner"
)

const rawEnvKey = "CODING_AGENTS_METER_GEMINI_STATS_TEXT"

type Collector struct {
	runner runner.CommandRunner
	parser Parser
}

func NewCollector() *Collector {
	return &Collector{runner: runner.OSCommandRunner{}, parser: NewParser()}
}

func (c *Collector) ID() string {
	return "gemini"
}

func (c *Collector) Collect(ctx context.Context, now time.Time, loc *time.Location) (usage.ProviderSnapshot, error) {
	// Tier 1: env var override (for testing / CI)
	raw := os.Getenv(rawEnvKey)
	if raw != "" {
		if windows, err := c.parser.Parse(raw, now, loc); err == nil {
			return usage.ProviderSnapshot{ID: c.ID(), Status: usage.ProviderStatusOK, Windows: windows}, nil
		} else {
			reason := shortenGeminiReason(err.Error())
			return usage.ProviderSnapshot{
				ID:     c.ID(),
				Status: usage.ProviderStatusUnknown,
				Windows: []usage.UsageWindow{
					usage.UnknownWindow(usage.WindowID("daily:unknown"), reason),
				},
			}, nil
		}
	}

	// Tier 2: direct API call via ~/.gemini/oauth_creds.json
	if windows, err := CollectViaAPI(ctx, now, loc); err == nil {
		return usage.ProviderSnapshot{ID: c.ID(), Status: usage.ProviderStatusOK, Windows: windows}, nil
	}

	// Tier 3: TUI expect scraping (fallback for auth issues, etc.)
	reason := "gemini usage rows not found"
	expectRaw, expectErr := runner.RunExpectGeminiStats(ctx)
	if windows, parseErr := c.parser.Parse(expectRaw, now, loc); parseErr == nil {
		return usage.ProviderSnapshot{ID: c.ID(), Status: usage.ProviderStatusOK, Windows: windows}, nil
	} else if expectRaw != "" {
		reason = parseErr.Error()
	}

	if expectErr != nil {
		reason = expectErr.Error()
	}

	reason = shortenGeminiReason(reason)
	return usage.ProviderSnapshot{
		ID:     c.ID(),
		Status: usage.ProviderStatusUnknown,
		Windows: []usage.UsageWindow{
			usage.UnknownWindow(usage.WindowID("daily:unknown"), reason),
		},
	}, nil
}

func shortenGeminiReason(reason string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return "gemini usage rows not found"
	}

	lower := strings.ToLower(reason)
	if strings.Contains(lower, "waiting for auth") || strings.Contains(lower, "signal: killed") {
		return "gemini TUI session timed out before stats panel rendered"
	}

	if len(reason) > 220 {
		return reason[:220]
	}

	return reason
}

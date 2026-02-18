package claude

import (
	"context"
	"os"
	"strings"
	"time"

	"aiusage/internal/domain/usage"
	"aiusage/internal/infra/runner"
)

const rawEnvKey = "CODING_AGENTS_METER_CLAUDE_USAGE_TEXT"

type Collector struct {
	runner runner.CommandRunner
	parser Parser
}

func NewCollector() *Collector {
	return &Collector{runner: runner.OSCommandRunner{}, parser: NewParser()}
}

func (c *Collector) ID() string {
	return "claude-code"
}

func (c *Collector) Collect(ctx context.Context, now time.Time, loc *time.Location) (usage.ProviderSnapshot, error) {
	raw := os.Getenv(rawEnvKey)
	fromEnv := raw != ""

	windows, err := c.parser.Parse(raw, now, loc)
	if err == nil {
		return usage.ProviderSnapshot{ID: c.ID(), Status: usage.ProviderStatusOK, Windows: windows}, nil
	}

	reason := err.Error()

	if !fromEnv {
		expectRaw, expectErr := runner.RunExpectClaudeUsage(ctx)
		if parsedWindows, parsedErr := c.parser.Parse(expectRaw, now, loc); parsedErr == nil {
			return usage.ProviderSnapshot{ID: c.ID(), Status: usage.ProviderStatusOK, Windows: parsedWindows}, nil
		} else {
			reason = shortenReason(parsedErr.Error())
		}

		if expectErr != nil {
			reason = shortenReason(expectErr.Error())
		}

		if shouldTryClaudeStatusFallback(reason) {
			expectRawStatus, expectStatusErr := runner.RunExpectSession(
				ctx,
				"claude",
				nil,
				`(?i)(-- INSERT --|❯|Try\s+"fix)`,
				`(?i)(Current session|Current week|Extra usage|Resets|settings|status)`,
				"/status",
				"/quit",
			)
			if parsedWindows, parsedErr := c.parser.Parse(expectRawStatus, now, loc); parsedErr == nil {
				return usage.ProviderSnapshot{ID: c.ID(), Status: usage.ProviderStatusOK, Windows: parsedWindows}, nil
			}
			if expectStatusErr != nil {
				reason = shortenReason(expectStatusErr.Error())
			}
		}
	}

	return usage.ProviderSnapshot{
		ID: c.ID(), Status: usage.ProviderStatusUnknown,
		Windows: []usage.UsageWindow{
			usage.UnknownWindow(usage.WindowRolling5H, reason),
			usage.UnknownWindow(usage.WindowWeekly, reason),
		},
	}, nil
}

func shouldTryClaudeStatusFallback(reason string) bool {
	reason = strings.ToLower(strings.TrimSpace(reason))
	if reason == "" {
		return true
	}

	return strings.Contains(reason, "usage windows not found") || strings.Contains(reason, "timed out")
}

func shortenReason(reason string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return "claude usage windows not found"
	}

	if len(reason) > 240 {
		if strings.Contains(strings.ToLower(reason), "signal: killed") {
			return "claude TUI session timed out before usage panel rendered"
		}
		return reason[:240]
	}

	return reason
}

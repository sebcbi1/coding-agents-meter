package codex

import (
	"context"
	"errors"
	"os"
	"time"

	"aiusage/internal/domain/usage"
	"aiusage/internal/infra/runner"
)

const rawEnvKey = "CODING_AGENTS_METER_CODEX_STATUS_TEXT"

type Collector struct {
	runner runner.CommandRunner
	parser Parser
}

func NewCollector() *Collector {
	return &Collector{runner: runner.OSCommandRunner{}, parser: NewParser()}
}

func (c *Collector) ID() string {
	return "codex"
}

func (c *Collector) Collect(ctx context.Context, now time.Time, loc *time.Location) (usage.ProviderSnapshot, error) {
	raw := os.Getenv(rawEnvKey)
	fromEnv := raw != ""
	parseReason := ""

	if raw == "" {
		if c.runner == nil {
			return usage.ProviderSnapshot{}, usage.NewDomainError(usage.ErrorKindCommand, "command runner is required")
		}

		output, err := c.runner.Run(ctx, "codex", "exec", "--skip-git-repo-check", "/status")
		raw = output
		if err != nil {
			parseReason = err.Error()
		}
	}

	windows, err := c.parser.Parse(raw, now, loc)
	if err == nil {
		return usage.ProviderSnapshot{ID: c.ID(), Status: usage.ProviderStatusOK, Windows: windows}, nil
	}

	if parseReason == "" {
		parseReason = err.Error()
	}

	if !fromEnv {
		sessionWindows, sessionErr := ExtractLatestSessionWindows(now, loc)
		if sessionErr == nil {
			return usage.ProviderSnapshot{ID: c.ID(), Status: usage.ProviderStatusOK, Windows: sessionWindows}, nil
		}
		parseReason = sessionErr.Error()
	}

	if parseReason != "" {
		err = errors.New(parseReason)
	}

	if err != nil {
		reason := "codex output did not include usage limits"
		if !errors.Is(err, context.DeadlineExceeded) {
			reason = parseReason
			if reason == "" {
				reason = err.Error()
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

	return usage.ProviderSnapshot{ID: c.ID(), Status: usage.ProviderStatusUnknown, Windows: []usage.UsageWindow{}}, nil
}

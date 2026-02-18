package codex

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"aiusage/internal/domain/usage"
	"aiusage/internal/timeutil"
)

type Parser struct{}

var (
	codex5hPattern     = regexp.MustCompile(`(?is)5h\s+limit:\s*\[.*?\]\s*([0-9]+(?:\.[0-9]+)?)%\s+left\s*\((resets[^)]*)\)`)
	codexWeeklyPattern = regexp.MustCompile(`(?is)Weekly\s+limit:\s*\[.*?\]\s*([0-9]+(?:\.[0-9]+)?)%\s+left\s*\((resets[^)]*)\)`)
	ansiPattern        = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)
	oscPattern         = regexp.MustCompile(`\x1b\][^\x07]*(?:\x07|\x1b\\)`)
	charBreakPattern   = regexp.MustCompile(`([A-Za-z0-9%])\s*\n\s*([A-Za-z0-9%])`)
)

func NewParser() Parser {
	return Parser{}
}

func (Parser) Parse(raw string, now time.Time, loc *time.Location) ([]usage.UsageWindow, error) {
	raw = normalizeRaw(raw)

	windows := make([]usage.UsageWindow, 0, 2)

	if window, err := parseCodexWindow(raw, codex5hPattern, usage.WindowRolling5H, now, loc); err == nil {
		windows = append(windows, window)
	}

	if window, err := parseCodexWindow(raw, codexWeeklyPattern, usage.WindowWeekly, now, loc); err == nil {
		windows = append(windows, window)
	}

	if len(windows) == 0 {
		return nil, fmt.Errorf("codex usage windows not found")
	}

	return windows, nil
}

func parseCodexWindow(raw string, pattern *regexp.Regexp, window usage.WindowID, now time.Time, loc *time.Location) (usage.UsageWindow, error) {
	matches := pattern.FindStringSubmatch(raw)
	if len(matches) != 3 {
		return usage.UsageWindow{}, fmt.Errorf("pattern not found for %s", window)
	}

	left, err := strconv.ParseFloat(strings.TrimSpace(matches[1]), 64)
	if err != nil {
		return usage.UsageWindow{}, fmt.Errorf("invalid left percent: %w", err)
	}

	resetPhrase := strings.TrimSpace(matches[2])
	resetAt, _, err := timeutil.ResolveReset(resetPhrase, now, loc)
	if err != nil {
		return usage.UsageWindow{}, fmt.Errorf("invalid reset phrase %q: %w", resetPhrase, err)
	}

	known, err := usage.KnownWindowFromLeft(window, left, resetAt, now, usage.SourceCLIStatus, usage.ConfidenceHigh)
	if err != nil {
		return usage.UsageWindow{}, err
	}
	known.RawExcerpt = usage.StringPtr(matches[0])

	return known, nil
}

func normalizeRaw(raw string) string {
	raw = strings.ReplaceAll(raw, "\r", "\n")
	raw = oscPattern.ReplaceAllString(raw, "")
	raw = ansiPattern.ReplaceAllString(raw, "")

	b := strings.Builder{}
	b.Grow(len(raw))
	for _, r := range raw {
		if r == '\n' || r == '\t' || r >= 32 {
			b.WriteRune(r)
		}
	}

	cleaned := b.String()
	for i := 0; i < 8; i++ {
		next := charBreakPattern.ReplaceAllString(cleaned, `$1$2`)
		if next == cleaned {
			break
		}
		cleaned = next
	}

	return cleaned
}

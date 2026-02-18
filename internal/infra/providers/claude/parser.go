package claude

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
	claudePercentUsedPattern  = regexp.MustCompile(`(?is)([0-9]+(?:\.[0-9]+)?)%\s*used`)
	claudeResetLinePattern    = regexp.MustCompile(`(?im)^\s*Rese[a-z]*\s*([^\n]+)`)
	claudeSessionBlockPattern = regexp.MustCompile(`(?is)Current\s*session.*?([0-9]+(?:\.[0-9]+)?)%\s*used.*?Rese[a-z]*\s*([^\n]+)`)
	claudeWeeklyBlockPattern  = regexp.MustCompile(`(?is)Current\s*week(?:\s*\(all\s*models\))?.*?([0-9]+(?:\.[0-9]+)?)%\s*used.*?Resets?\s*([^\n]+)`)
	claudeMonthDayCompact     = regexp.MustCompile(`([A-Za-z]{3})([0-9]{1,2})`)
	claudeAtCompact           = regexp.MustCompile(`([0-9]{1,2})at([0-9]{1,2}(?::[0-9]{2})?(?:am|pm))`)
	claudeParenCompact        = regexp.MustCompile(`(?i)(am|pm)\(`)
	ansiPattern               = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)
	oscPattern                = regexp.MustCompile(`\x1b\][^\x07]*(?:\x07|\x1b\\)`)
)

func NewParser() Parser {
	return Parser{}
}

func (Parser) Parse(raw string, now time.Time, loc *time.Location) ([]usage.UsageWindow, error) {
	raw = normalizeRaw(raw)

	windows := make([]usage.UsageWindow, 0, 2)

	if window, err := parseClaudeBlock(raw, claudeSessionBlockPattern, usage.WindowRolling5H, now, loc); err == nil {
		windows = append(windows, window)
	}

	if window, err := parseClaudeBlock(raw, claudeWeeklyBlockPattern, usage.WindowWeekly, now, loc); err == nil {
		windows = append(windows, window)
	}

	if len(windows) > 0 {
		return windows, nil
	}

	sessionSection := sectionForHeading(raw, "Current session", []string{"Current week"})
	if window, err := parseClaudeSection(sessionSection, usage.WindowRolling5H, now, loc); err == nil {
		windows = append(windows, window)
	}

	weeklySection := sectionForHeading(raw, "Current week", nil)
	if window, err := parseClaudeSection(weeklySection, usage.WindowWeekly, now, loc); err == nil {
		windows = append(windows, window)
	}

	if len(windows) == 0 {
		return nil, fmt.Errorf("claude usage windows not found")
	}

	return windows, nil
}

func parseClaudeBlock(raw string, pattern *regexp.Regexp, window usage.WindowID, now time.Time, loc *time.Location) (usage.UsageWindow, error) {
	matches := pattern.FindStringSubmatch(raw)
	if len(matches) != 3 {
		return usage.UsageWindow{}, fmt.Errorf("pattern not found for %s", window)
	}

	used, err := strconv.ParseFloat(strings.TrimSpace(matches[1]), 64)
	if err != nil {
		return usage.UsageWindow{}, fmt.Errorf("invalid used percent: %w", err)
	}

	resetPhrase := "resets " + normalizeClaudeResetPhrase(strings.TrimSpace(matches[2]))
	resetAt, _, err := timeutil.ResolveReset(resetPhrase, now, loc)
	if err != nil {
		return usage.UsageWindow{}, fmt.Errorf("invalid reset phrase %q: %w", resetPhrase, err)
	}

	known, err := usage.KnownWindowFromUsed(window, used, resetAt, now, usage.SourceCLIUsage, usage.ConfidenceHigh)
	if err != nil {
		return usage.UsageWindow{}, err
	}
	known.RawExcerpt = usage.StringPtr(matches[0])
	return known, nil
}

func parseClaudeSection(section string, window usage.WindowID, now time.Time, loc *time.Location) (usage.UsageWindow, error) {
	section = strings.TrimSpace(section)
	if section == "" {
		return usage.UsageWindow{}, fmt.Errorf("section empty for %s", window)
	}

	percentMatch := claudePercentUsedPattern.FindStringSubmatch(section)
	if len(percentMatch) != 2 {
		return usage.UsageWindow{}, fmt.Errorf("pattern not found for %s", window)
	}

	used, err := strconv.ParseFloat(strings.TrimSpace(percentMatch[1]), 64)
	if err != nil {
		return usage.UsageWindow{}, fmt.Errorf("invalid used percent: %w", err)
	}

	resetMatch := claudeResetLinePattern.FindStringSubmatch(section)
	if len(resetMatch) != 2 {
		return usage.UsageWindow{}, fmt.Errorf("reset line not found for %s", window)
	}

	resetPhrase := "resets " + normalizeClaudeResetPhrase(strings.TrimSpace(resetMatch[1]))
	resetAt, _, err := timeutil.ResolveReset(resetPhrase, now, loc)
	if err != nil {
		return usage.UsageWindow{}, fmt.Errorf("invalid reset phrase %q: %w", resetPhrase, err)
	}

	known, err := usage.KnownWindowFromUsed(window, used, resetAt, now, usage.SourceCLIUsage, usage.ConfidenceHigh)
	if err != nil {
		return usage.UsageWindow{}, err
	}
	known.RawExcerpt = usage.StringPtr(section)
	return known, nil
}

func sectionForHeading(raw string, heading string, nextHeadings []string) string {
	lowerRaw := strings.ToLower(raw)
	start := strings.Index(lowerRaw, strings.ToLower(heading))
	if start < 0 {
		return ""
	}

	end := len(raw)
	for _, nextHeading := range nextHeadings {
		idx := strings.Index(lowerRaw[start+1:], strings.ToLower(nextHeading))
		if idx >= 0 {
			candidate := start + 1 + idx
			if candidate < end {
				end = candidate
			}
		}
	}

	return raw[start:end]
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

	return b.String()
}

func normalizeClaudeResetPhrase(value string) string {
	value = strings.TrimSpace(value)
	value = claudeMonthDayCompact.ReplaceAllString(value, `$1 $2`)
	value = claudeAtCompact.ReplaceAllString(value, `$1 at $2`)
	value = claudeParenCompact.ReplaceAllString(value, `$1 (`)
	return value
}

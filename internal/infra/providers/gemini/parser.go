package gemini

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"aiusage/internal/domain/usage"
)

type Parser struct{}

var (
	geminiRowPattern = regexp.MustCompile(`(?im)(gemini-[a-z0-9.-]+).*?([0-9]+(?:\.[0-9]+)?)%\s*\(Resets\s+in\s+([0-9hms ]+)[^)]*\)`)
	ansiPattern      = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)
	oscPattern       = regexp.MustCompile(`\x1b\][^\x07]*(?:\x07|\x1b\\)`)
)

func NewParser() Parser {
	return Parser{}
}

func (Parser) Parse(raw string, now time.Time, loc *time.Location) ([]usage.UsageWindow, error) {
	raw = normalizeRaw(raw)

	rows := geminiRowPattern.FindAllStringSubmatch(raw, -1)
	if len(rows) == 0 {
		return nil, fmt.Errorf("gemini usage rows not found")
	}

	windowsByModel := make(map[string]usage.UsageWindow, len(rows))
	modelOrder := make([]string, 0, len(rows))

	for _, row := range rows {
		if len(row) != 4 {
			continue
		}

		modelID := strings.TrimSpace(row[1])
		if modelID == "" {
			continue
		}

		left, err := strconv.ParseFloat(strings.TrimSpace(row[2]), 64)
		if err != nil {
			continue
		}

		durationToken := strings.TrimSpace(row[3])
		duration, err := parseGeminiDurationToken(durationToken)
		if err != nil {
			continue
		}

		seconds := int64(duration.Seconds())
		if seconds <= 0 {
			continue
		}

		resetAt := now.Add(time.Duration(seconds) * time.Second)
		window, err := usage.KnownWindowFromLeft(
			usage.WindowID("daily:"+modelID),
			left,
			resetAt,
			now,
			usage.SourceCLIStatus,
			usage.ConfidenceMedium,
		)
		if err != nil {
			continue
		}

		excerpt := modelID + " | " + durationToken
		window.RawExcerpt = usage.StringPtr(excerpt)

		if _, exists := windowsByModel[modelID]; !exists {
			modelOrder = append(modelOrder, modelID)
		}
		windowsByModel[modelID] = window
	}

	if len(windowsByModel) == 0 {
		return nil, fmt.Errorf("gemini rows found but unusable")
	}

	windows := make([]usage.UsageWindow, 0, len(modelOrder))
	for _, modelID := range modelOrder {
		windows = append(windows, windowsByModel[modelID])
	}

	return windows, nil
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

func parseGeminiDurationToken(token string) (time.Duration, error) {
	token = strings.TrimSpace(strings.ToLower(token))
	if token == "" {
		return 0, fmt.Errorf("empty duration token")
	}

	parts := strings.Fields(token)
	if len(parts) == 0 {
		return 0, fmt.Errorf("invalid duration token")
	}

	var total time.Duration
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if len(part) < 2 {
			continue
		}

		unit := part[len(part)-1]
		valueText := part[:len(part)-1]
		value, err := strconv.Atoi(valueText)
		if err != nil {
			continue
		}

		switch unit {
		case 'h':
			total += time.Duration(value) * time.Hour
		case 'm':
			total += time.Duration(value) * time.Minute
		case 's':
			total += time.Duration(value) * time.Second
		}
	}

	if total == 0 {
		return 0, fmt.Errorf("unsupported duration token: %q", token)
	}

	return total, nil
}

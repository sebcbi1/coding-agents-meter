package usage

import (
	"math"
	"time"
)

const SchemaVersion = "1.0"

type Clock interface {
	Now() time.Time
}

// round1 rounds a percent value to one decimal place.
func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func PercentsFromUsed(used float64) (float64, float64, error) {
	parsed, err := NewPercent(used)
	if err != nil {
		return 0, 0, err
	}
	usedValue := round1(parsed.Float64())
	leftValue := round1(100 - usedValue)
	return usedValue, leftValue, nil
}

func PercentsFromLeft(left float64) (float64, float64, error) {
	parsed, err := NewPercent(left)
	if err != nil {
		return 0, 0, err
	}
	leftValue := round1(parsed.Float64())
	usedValue := round1(100 - leftValue)
	return usedValue, leftValue, nil
}

func TimeLeftSeconds(now time.Time, resetAt time.Time) int64 {
	delta := resetAt.Sub(now)
	if delta < 0 {
		return 0
	}
	return int64(delta.Seconds())
}

func UnknownWindow(window WindowID, reason string) UsageWindow {
	return UsageWindow{
		Window:          window,
		UsedPercent:     nil,
		LeftPercent:     nil,
		ResetAt:         nil,
		TimeLeftSeconds: nil,
		Status:          WindowStatusUnknown,
		Reason:          StringPtr(reason),
		Source:          SourceNone,
		Confidence:      ConfidenceLow,
	}
}

func KnownWindowFromUsed(
	window WindowID,
	used float64,
	resetAt time.Time,
	now time.Time,
	source Source,
	confidence Confidence,
) (UsageWindow, error) {
	usedPercent, leftPercent, err := PercentsFromUsed(used)
	if err != nil {
		return UsageWindow{}, err
	}

	timeLeft := TimeLeftSeconds(now, resetAt)

	return UsageWindow{
		Window:          window,
		UsedPercent:     Float64Ptr(usedPercent),
		LeftPercent:     Float64Ptr(leftPercent),
		ResetAt:         TimePtr(resetAt),
		TimeLeftSeconds: Int64Ptr(timeLeft),
		Status:          WindowStatusOK,
		Source:          source,
		Confidence:      confidence,
	}, nil
}

func KnownWindowFromLeft(
	window WindowID,
	left float64,
	resetAt time.Time,
	now time.Time,
	source Source,
	confidence Confidence,
) (UsageWindow, error) {
	usedPercent, leftPercent, err := PercentsFromLeft(left)
	if err != nil {
		return UsageWindow{}, err
	}

	timeLeft := TimeLeftSeconds(now, resetAt)

	return UsageWindow{
		Window:          window,
		UsedPercent:     Float64Ptr(usedPercent),
		LeftPercent:     Float64Ptr(leftPercent),
		ResetAt:         TimePtr(resetAt),
		TimeLeftSeconds: Int64Ptr(timeLeft),
		Status:          WindowStatusOK,
		Source:          source,
		Confidence:      confidence,
	}, nil
}

func BuildReport(now time.Time, timezone string, providers []ProviderSnapshot) Report {
	return Report{
		SchemaVersion: SchemaVersion,
		GeneratedAt:   now,
		Timezone:      timezone,
		Providers:     providers,
	}
}

func ReportExitCode(report Report) int {
	if len(report.Providers) == 0 {
		return 2
	}

	hasOK := false
	hasData := false
	allOK := true

	for _, provider := range report.Providers {
		if len(provider.Windows) > 0 {
			hasData = true
		}

		if provider.Status == ProviderStatusOK {
			hasOK = true
		} else {
			allOK = false
		}
	}

	if hasOK && allOK {
		return 0
	}

	if hasOK || hasData {
		return 1
	}

	return 2
}

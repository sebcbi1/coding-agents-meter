package usage

import "time"

type WindowID string

const (
	WindowRolling3H      WindowID = "rolling_3h"
	WindowRolling5H      WindowID = "rolling_5h"
	WindowWeekly         WindowID = "weekly"
	WindowDaily          WindowID = "daily"
	WindowPremiumMonthly WindowID = "monthly"
)

type ProviderStatus string

const (
	ProviderStatusOK      ProviderStatus = "ok"
	ProviderStatusPartial ProviderStatus = "partial"
	ProviderStatusError   ProviderStatus = "error"
	ProviderStatusUnknown ProviderStatus = "unknown"
)

type WindowStatus string

const (
	WindowStatusOK      WindowStatus = "ok"
	WindowStatusUnknown WindowStatus = "unknown"
)

type Source string

const (
	SourceCLIStatus Source = "cli_status"
	SourceCLIUsage  Source = "cli_usage"
	SourceNone      Source = "none"
)

type Confidence string

const (
	ConfidenceHigh   Confidence = "high"
	ConfidenceMedium Confidence = "medium"
	ConfidenceLow    Confidence = "low"
)

type ErrorKind string

const (
	ErrorKindAuth              ErrorKind = "auth_error"
	ErrorKindCommand           ErrorKind = "command_error"
	ErrorKindTimeout           ErrorKind = "timeout_error"
	ErrorKindParse             ErrorKind = "parse_error"
	ErrorKindUnsupportedWindow ErrorKind = "unsupported_window"
	ErrorKindConfig            ErrorKind = "config_error"
)

type ProviderError struct {
	Kind    ErrorKind `json:"kind"`
	Message string    `json:"message"`
}

type UsageWindow struct {
	Window          WindowID     `json:"window"`
	UsedPercent     *float64     `json:"used_percent"`
	LeftPercent     *float64     `json:"left_percent"`
	ResetAt         *time.Time   `json:"reset_at"`
	TimeLeftSeconds *int64       `json:"time_left_seconds"`
	Status          WindowStatus `json:"status"`
	Reason          *string      `json:"reason,omitempty"`
	Source          Source       `json:"source"`
	Confidence      Confidence   `json:"confidence"`
	RawExcerpt      *string      `json:"raw_excerpt,omitempty"`
}

type ProviderSnapshot struct {
	ID      string         `json:"id"`
	Status  ProviderStatus `json:"status"`
	Windows []UsageWindow  `json:"windows"`
	Error   *ProviderError `json:"error,omitempty"`
}

type Report struct {
	SchemaVersion string             `json:"schema_version"`
	GeneratedAt   time.Time          `json:"generated_at"`
	Timezone      string             `json:"timezone"`
	Providers     []ProviderSnapshot `json:"providers"`
}

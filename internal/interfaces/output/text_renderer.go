package output

import (
	"fmt"
	"math"
	"strings"
	"text/tabwriter"
	"time"

	"aiusage/internal/domain/usage"
)

func RenderText(report usage.Report) string {
	var builder strings.Builder
	writer := tabwriter.NewWriter(&builder, 0, 0, 2, ' ', 0)

	fmt.Fprintln(writer, "PROVIDER\tWINDOW\tUSED\tLEFT\tRESETS IN\tRESET AT\tSTATUS")

	for _, provider := range report.Providers {
		if len(provider.Windows) == 0 {
			fmt.Fprintf(writer, "%s\t--\t--\t--\t--\t--\t%s\n", provider.ID, provider.Status)
			continue
		}

		for _, window := range provider.Windows {
			fmt.Fprintf(
				writer,
				"%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
				provider.ID,
				window.Window,
				formatPercent(window.UsedPercent),
				formatPercent(window.LeftPercent),
				formatDuration(window.TimeLeftSeconds),
				formatTime(window.ResetAt),
				window.Status,
			)
		}
	}

	_ = writer.Flush()
	return builder.String()
}

func formatPercent(value *float64) string {
	if value == nil {
		return "--"
	}

	rounded := math.Round(*value)
	if math.Abs(*value-rounded) < 0.000001 {
		return fmt.Sprintf("%.0f%%", rounded)
	}

	return fmt.Sprintf("%.1f%%", *value)
}

func formatDuration(seconds *int64) string {
	if seconds == nil {
		return "--"
	}

	return toCompactDuration(time.Duration(*seconds) * time.Second)
}

func formatTime(value *time.Time) string {
	if value == nil {
		return "--"
	}

	return value.Format(time.RFC3339)
}

func toCompactDuration(duration time.Duration) string {
	if duration < 0 {
		duration = 0
	}

	days := duration / (24 * time.Hour)
	duration -= days * 24 * time.Hour
	hours := duration / time.Hour
	duration -= hours * time.Hour
	minutes := duration / time.Minute

	switch {
	case days > 0:
		if hours > 0 {
			return fmt.Sprintf("%dd%dh", days, hours)
		}
		return fmt.Sprintf("%dd", days)
	case hours > 0:
		if minutes > 0 {
			return fmt.Sprintf("%dh%dm", hours, minutes)
		}
		return fmt.Sprintf("%dh", hours)
	default:
		return fmt.Sprintf("%dm", minutes)
	}
}

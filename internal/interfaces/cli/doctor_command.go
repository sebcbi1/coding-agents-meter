package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	appdoctor "aiusage/internal/app/doctor"
	appstatus "aiusage/internal/app/status"
	"aiusage/internal/domain/usage"
	"aiusage/internal/infra/clock"
)

func runDoctor(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = printDoctorUsage

	var providerFilter string
	var format string
	var timezone string
	var timeout time.Duration

	fs.StringVar(&providerFilter, "provider", "", "comma-separated providers")
	fs.StringVar(&format, "format", "text", "output format: text|json")
	fs.StringVar(&timezone, "timezone", "", "IANA timezone")
	fs.DurationVar(&timeout, "timeout", 10*time.Second, "timeout per provider check")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		fmt.Fprintf(os.Stderr, "failed to parse flags: %v\n", err)
		return 3
	}

	if format != "text" && format != "json" {
		fmt.Fprintf(os.Stderr, "invalid --format %q (expected text|json)\n", format)
		return 3
	}

	providers, err := selectProviders(providerFilter)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 3
	}

	checkers := make([]appdoctor.Checker, 0, len(providers))
	realClock := clock.Real{}
	for _, provider := range providers {
		checkers = append(checkers, providerChecker{
			provider: provider,
			clock:    realClock,
			timezone: timezone,
		})
	}

	results := appdoctor.UseCase{Checkers: checkers, TimeoutPerCheck: timeout}.Execute(ctx)

	if format == "json" {
		payload, marshalErr := json.MarshalIndent(results, "", "  ")
		if marshalErr != nil {
			fmt.Fprintf(os.Stderr, "json render failed: %v\n", marshalErr)
			return 2
		}
		fmt.Fprintln(os.Stdout, string(payload))
	} else {
		for _, result := range results {
			fmt.Fprintf(os.Stdout, "%s\t%s\t%s\n", result.ProviderID, strings.ToUpper(string(result.Status)), result.Message)
		}
	}

	for _, result := range results {
		if result.Status == appdoctor.ResultStatusError {
			return 1
		}
	}

	return 0
}

type providerChecker struct {
	provider appstatus.Provider
	clock    usage.Clock
	timezone string
}

func (c providerChecker) ID() string {
	return c.provider.ID()
}

func (c providerChecker) Check(ctx context.Context) appdoctor.Result {
	loc, err := resolveDoctorLocation(c.timezone)
	if err != nil {
		return appdoctor.Result{
			ProviderID: c.provider.ID(),
			Status:     appdoctor.ResultStatusError,
			Message:    err.Error(),
		}
	}

	snapshot, err := c.provider.Collect(ctx, c.clock.Now(), loc)
	if err != nil {
		return appdoctor.Result{
			ProviderID: c.provider.ID(),
			Status:     appdoctor.ResultStatusError,
			Message:    err.Error(),
		}
	}

	switch snapshot.Status {
	case usage.ProviderStatusOK:
		return appdoctor.Result{
			ProviderID: c.provider.ID(),
			Status:     appdoctor.ResultStatusOK,
			Message:    "provider healthy",
		}
	case usage.ProviderStatusError:
		message := "provider reported error status"
		if snapshot.Error != nil {
			message = snapshot.Error.Message
		}
		return appdoctor.Result{
			ProviderID: c.provider.ID(),
			Status:     appdoctor.ResultStatusError,
			Message:    message,
		}
	default:
		return appdoctor.Result{
			ProviderID: c.provider.ID(),
			Status:     appdoctor.ResultStatusWarn,
			Message:    "provider collector scaffolded but not fully implemented",
		}
	}
}

func resolveDoctorLocation(timezone string) (*time.Location, error) {
	if timezone == "" {
		return time.Local, nil
	}

	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q: %w", timezone, err)
	}

	return loc, nil
}

func printDoctorUsage() {
	fmt.Fprintln(os.Stderr, "Usage: coding-agents-meter doctor [--provider <ids>] [--format text|json] [--timezone <IANA TZ>] [--timeout <duration>]")
}

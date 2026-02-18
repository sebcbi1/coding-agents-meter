package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	appstatus "aiusage/internal/app/status"
	"aiusage/internal/domain/usage"
	"aiusage/internal/infra/clock"
	"aiusage/internal/infra/providers/claude"
	"aiusage/internal/infra/providers/codex"
	"aiusage/internal/infra/providers/copilot"
	"aiusage/internal/infra/providers/gemini"
	"aiusage/internal/infra/providers/minimax"
	"aiusage/internal/infra/providers/zai"
	"aiusage/internal/interfaces/output"
	sping "github.com/briandowns/spinner"
)

func Run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		return runStatus(ctx, nil)
	}

	switch args[0] {
	case "status":
		return runStatus(ctx, args[1:])
	case "doctor":
		return runDoctor(ctx, args[1:])
	case "tmux":
		return runTmux(ctx, args[1:])
	case "help", "-h", "--help":
		printRootUsage()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", args[0])
		printRootUsage()
		return 3
	}
}

func runStatus(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = printStatusUsage

	var providerFilter string
	var format string
	var windowFilter string
	var timezone string
	var timeout time.Duration

	fs.StringVar(&providerFilter, "provider", "", "comma-separated providers")
	fs.StringVar(&format, "format", "text", "output format: text|json")
	fs.StringVar(&windowFilter, "window", "", "comma-separated windows")
	fs.StringVar(&timezone, "timezone", "", "IANA timezone")
	fs.DurationVar(&timeout, "timeout", 10*time.Second, "timeout per provider")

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

	useCase := appstatus.UseCase{
		Providers:          providers,
		TimeoutPerProvider: timeout,
		Timezone:           timezone,
		Clock:              clock.Real{},
	}

	report, err := executeStatus(useCase, ctx, format == "text")
	if err != nil {
		fmt.Fprintf(os.Stderr, "status execution failed: %v\n", err)
		return 2
	}

	report = filterReportByWindows(report, parseCSV(windowFilter))

	switch format {
	case "json":
		payload, renderErr := output.RenderJSON(report, true)
		if renderErr != nil {
			fmt.Fprintf(os.Stderr, "json render failed: %v\n", renderErr)
			return 2
		}
		fmt.Fprintln(os.Stdout, string(payload))
	default:
		fmt.Fprint(os.Stdout, output.RenderText(report))
	}

	return usage.ReportExitCode(report)
}

func executeStatus(useCase appstatus.UseCase, ctx context.Context, withSpinner bool) (usage.Report, error) {
	if !withSpinner || !stderrIsTerminal() {
		return useCase.Execute(ctx)
	}

	s := sping.New(sping.CharSets[14], 120*time.Millisecond, sping.WithWriter(os.Stderr))
	s.Suffix = " Collecting usage..."
	s.Start()
	report, err := useCase.Execute(ctx)
	s.Stop()

	return report, err
}

func stderrIsTerminal() bool {
	info, err := os.Stderr.Stat()
	if err != nil {
		return false
	}

	return (info.Mode() & os.ModeCharDevice) != 0
}

func allProviders() []appstatus.Provider {
	return []appstatus.Provider{
		claude.NewCollector(),
		codex.NewCollector(),
		gemini.NewCollector(),
		copilot.NewCollector(),
		minimax.NewCollector(),
		zai.NewCollector(),
	}
}

func selectProviders(filter string) ([]appstatus.Provider, error) {
	providers := allProviders()
	if strings.TrimSpace(filter) == "" {
		return providers, nil
	}

	byID := make(map[string]appstatus.Provider, len(providers))
	for _, provider := range providers {
		byID[provider.ID()] = provider
	}

	aliases := map[string]string{
		"gemini-cli":  "gemini",
		"copilot-cli": "copilot",
		"minimax-cli": "minimax",
		"z-ai-cli":    "z-ai",
	}

	selected := make([]appstatus.Provider, 0)
	for _, id := range parseCSV(filter) {
		if canonical, ok := aliases[id]; ok {
			id = canonical
		}

		provider, ok := byID[id]
		if !ok {
			ids := make([]string, 0, len(byID))
			for key := range byID {
				ids = append(ids, key)
			}
			sort.Strings(ids)
			return nil, fmt.Errorf("unknown provider %q (available: %s)", id, strings.Join(ids, ", "))
		}
		selected = append(selected, provider)
	}

	return selected, nil
}

func filterReportByWindows(report usage.Report, windows []string) usage.Report {
	if len(windows) == 0 {
		return report
	}

	for i, window := range windows {
		if window == "premium_monthly" {
			windows[i] = string(usage.WindowPremiumMonthly)
		}
	}

	allowed := make(map[string]struct{}, len(windows))
	for _, window := range windows {
		allowed[window] = struct{}{}
	}

	filteredProviders := make([]usage.ProviderSnapshot, 0, len(report.Providers))
	for _, provider := range report.Providers {
		filteredWindows := make([]usage.UsageWindow, 0, len(provider.Windows))
		for _, window := range provider.Windows {
			if _, ok := allowed[string(window.Window)]; ok {
				filteredWindows = append(filteredWindows, window)
			}
		}

		provider.Windows = filteredWindows
		filteredProviders = append(filteredProviders, provider)
	}

	report.Providers = filteredProviders
	return report
}

func parseCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}

	parts := strings.Split(value, ",")
	items := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		items = append(items, trimmed)
	}

	return items
}

func printRootUsage() {
	fmt.Fprintln(os.Stdout, "Usage: coding-agents-meter <command> [flags]")
	fmt.Fprintln(os.Stdout, "")
	fmt.Fprintln(os.Stdout, "Commands:")
	fmt.Fprintln(os.Stdout, "  status   Show provider usage")
	fmt.Fprintln(os.Stdout, "  doctor   Check provider readiness")
	fmt.Fprintln(os.Stdout, "  tmux     Render compact tmux segment")
}

func printStatusUsage() {
	fmt.Fprintln(os.Stderr, "Usage: coding-agents-meter status [--provider <ids>] [--format text|json] [--window <ids>] [--timezone <IANA TZ>] [--timeout <duration>]")
}

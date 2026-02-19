package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	appstatus "aiusage/internal/app/status"
	"aiusage/internal/domain/usage"
	"aiusage/internal/infra/clock"
	toml "github.com/pelletier/go-toml/v2"
)

const defaultCacheTTL = 5 * time.Minute

type tmuxConfig struct {
	Segments   []tmuxSegmentSpec
	Timeout    time.Duration
	Separator  string
	Thresholds tmuxThresholds
	Labels     map[string]string
	Colors     tmuxColors
	Format     string
	CacheTTL   time.Duration // 0 = disabled
}

type tmuxThresholds struct {
	Yellow float64 `json:"yellow"`
	Red    float64 `json:"red"`
}

type tmuxColors struct {
	Green  string `json:"green"`
	Yellow string `json:"yellow"`
	Red    string `json:"red"`
	Dim    string `json:"dim"`
	Sep    string `json:"sep"`
}

type tmuxSegment struct {
	Label   string
	Used    *float64
	Seconds *int64
}

type tmuxSegmentSpec struct {
	Provider string
	Window   string
}

type tmuxFile struct {
	Tmux tmuxFileSection `toml:"tmux"`
}

type tmuxFileSection struct {
	Segments   []string          `toml:"segments"`
	Providers  []string          `toml:"providers"`
	Windows    []string          `toml:"windows"`
	Timeout    string            `toml:"timeout"`
	Separator  string            `toml:"separator"`
	Format     string            `toml:"format"`
	CacheTTL   string            `toml:"cache_ttl"`
	Labels     map[string]string `toml:"labels"`
	Thresholds tmuxFileThreshold `toml:"thresholds"`
	Colors     tmuxFileColors    `toml:"colors"`
}

type tmuxFileThreshold struct {
	Yellow *float64 `toml:"yellow"`
	Red    *float64 `toml:"red"`
}

type tmuxFileColors struct {
	Green  string `toml:"green"`
	Yellow string `toml:"yellow"`
	Red    string `toml:"red"`
	Dim    string `toml:"dim"`
	Sep    string `toml:"sep"`
}

func runTmux(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("tmux", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = printTmuxUsage

	formatFlag := "auto"
	printConfig := false
	cacheFlag := ""
	fs.StringVar(&formatFlag, "format", "auto", "output format: auto|tmux|plain")
	fs.BoolVar(&printConfig, "print-config", false, "print resolved tmux config as toml")
	fs.StringVar(&cacheFlag, "cache", "", "cache TTL (e.g. 5m); 0 to disable; overrides config")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		fmt.Fprintf(os.Stderr, "failed to parse flags: %v\n", err)
		return 3
	}

	cfg, sourcePath, err := loadTmuxConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load tmux config: %v\n", err)
		return 3
	}

	// --cache flag overrides config
	if strings.TrimSpace(cacheFlag) != "" {
		if cacheFlag == "0" {
			cfg.CacheTTL = 0
		} else {
			d, err := time.ParseDuration(strings.TrimSpace(cacheFlag))
			if err != nil {
				fmt.Fprintf(os.Stderr, "invalid --cache value %q: %v\n", cacheFlag, err)
				return 3
			}
			cfg.CacheTTL = d
		}
	}

	renderFormat := resolveTmuxFormat(formatFlag, cfg.Format)
	if renderFormat == "" {
		fmt.Fprintln(os.Stderr, "invalid --format (expected auto|tmux|plain)")
		return 3
	}

	if printConfig {
		type printThresholds struct {
			Yellow float64 `toml:"yellow"`
			Red    float64 `toml:"red"`
		}
		type printColors struct {
			Green  string `toml:"green"`
			Yellow string `toml:"yellow"`
			Red    string `toml:"red"`
			Dim    string `toml:"dim"`
			Sep    string `toml:"sep"`
		}
		type printTmux struct {
			Segments   []string          `toml:"segments"`
			Timeout    string            `toml:"timeout"`
			Separator  string            `toml:"separator"`
			Format     string            `toml:"format"`
			CacheTTL   string            `toml:"cache_ttl"`
			Labels     map[string]string `toml:"labels"`
			Thresholds printThresholds   `toml:"thresholds"`
			Colors     printColors       `toml:"colors"`
		}
		type printPayload struct {
			Tmux printTmux `toml:"tmux"`
		}

		cacheTTLStr := cfg.CacheTTL.String()
		if cfg.CacheTTL == 0 {
			cacheTTLStr = "0"
		}
		payload := printPayload{
			Tmux: printTmux{
				Segments:  formatSegmentSpecs(cfg.Segments),
				Timeout:   cfg.Timeout.String(),
				Separator: cfg.Separator,
				Format:    cfg.Format,
				CacheTTL:  cacheTTLStr,
				Labels:    cfg.Labels,
				Thresholds: printThresholds{
					Yellow: cfg.Thresholds.Yellow,
					Red:    cfg.Thresholds.Red,
				},
				Colors: printColors{
					Green:  cfg.Colors.Green,
					Yellow: cfg.Colors.Yellow,
					Red:    cfg.Colors.Red,
					Dim:    cfg.Colors.Dim,
					Sep:    cfg.Colors.Sep,
				},
			},
		}

		data, err := toml.Marshal(payload)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to render config: %v\n", err)
			return 2
		}
		if sourcePath != "" {
			fmt.Fprintf(os.Stdout, "# loaded from %s\n", sourcePath)
		}
		fmt.Fprintln(os.Stdout, string(data))
		return 0
	}

	if renderFormat == "auto" {
		if strings.TrimSpace(os.Getenv("TMUX")) != "" {
			renderFormat = "tmux"
		} else {
			renderFormat = "plain"
		}
	}

	// Serve from cache if valid
	if cfg.CacheTTL > 0 {
		cacheFile := tmuxCachePath(cfg)
		if cached, ok := readTmuxCache(cacheFile, cfg.CacheTTL); ok {
			fmt.Fprint(os.Stdout, cached)
			return 0
		}
	}

	providerIDs := providerIDsFromSpecs(cfg.Segments)
	providers, err := selectProviders(strings.Join(providerIDs, ","))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 3
	}

	report, err := appstatus.UseCase{
		Providers:          providers,
		TimeoutPerProvider: cfg.Timeout,
		Timezone:           "",
		Clock:              clock.Real{},
	}.Execute(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tmux status execution failed: %v\n", err)
		return 2
	}

	segments := buildTmuxSegments(report, cfg)

	var output string
	if renderFormat == "plain" {
		output = renderPlainTmuxSegments(segments, cfg)
	} else {
		output = renderTmuxSegments(segments, cfg)
	}

	// Write to cache
	if cfg.CacheTTL > 0 {
		_ = writeTmuxCache(tmuxCachePath(cfg), output)
	}

	fmt.Fprint(os.Stdout, output)
	return 0
}

// tmuxCachePath returns the OS temp-dir cache file path for the current segment config.
func tmuxCachePath(cfg tmuxConfig) string {
	// Build a short stable key from the segment specs so different configs
	// don't collide.
	key := strings.Join(formatSegmentSpecs(cfg.Segments), "_")
	key = strings.NewReplacer(":", "-", "/", "-", " ", "").Replace(key)
	if len(key) > 64 {
		key = key[:64]
	}
	return filepath.Join(os.TempDir(), "coding-agents-meter-tmux-"+key+".cache")
}

// readTmuxCache returns cached content if the file exists and is younger than ttl.
func readTmuxCache(path string, ttl time.Duration) (string, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return "", false
	}
	if time.Since(info.ModTime()) > ttl {
		return "", false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(data), true
}

// writeTmuxCache writes content to the cache file atomically via a temp file.
func writeTmuxCache(path string, content string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func defaultTmuxConfig() tmuxConfig {
	return tmuxConfig{
		Segments: []tmuxSegmentSpec{
			{Provider: "claude-code", Window: string(usage.WindowRolling5H)},
			{Provider: "codex", Window: string(usage.WindowRolling5H)},
			{Provider: "copilot", Window: string(usage.WindowPremiumMonthly)},
		},
		Timeout:   5 * time.Second,
		Separator: " | ",
		Thresholds: tmuxThresholds{
			Yellow: 50,
			Red:    80,
		},
		Labels: map[string]string{
			"claude-code": "claude",
			"codex":       "codex",
			"copilot":     "copilot",
		},
		Colors: tmuxColors{
			Green:  "#{@thm_green}",
			Yellow: "#{@thm_yellow}",
			Red:    "#{@thm_red}",
			Dim:    "#{@thm_overlay_1}",
			Sep:    "#{@thm_overlay_0}",
		},
		Format:   "auto",
		CacheTTL: defaultCacheTTL,
	}
}

func loadTmuxConfig() (tmuxConfig, string, error) {
	cfg := defaultTmuxConfig()

	path, ok, err := discoverTmuxConfigPath()
	if err != nil {
		return cfg, "", err
	}
	if !ok {
		return cfg, "", nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, "", err
	}

	var file tmuxFile
	if err := toml.Unmarshal(data, &file); err != nil {
		return cfg, "", err
	}

	section := file.Tmux
	if len(section.Segments) > 0 {
		segments, err := parseSegmentSpecs(section.Segments)
		if err != nil {
			return cfg, "", err
		}
		cfg.Segments = segments
	} else if len(section.Providers) > 0 || len(section.Windows) > 0 {
		providers := normalizeList(section.Providers)
		windows := normalizeList(section.Windows)
		if len(providers) > 0 && len(windows) > 0 {
			cfg.Segments = make([]tmuxSegmentSpec, 0, len(providers))
			for _, provider := range providers {
				cfg.Segments = append(cfg.Segments, tmuxSegmentSpec{Provider: provider, Window: chooseLegacyWindowForProvider(provider, windows)})
			}
		}
	}
	if strings.TrimSpace(section.Timeout) != "" {
		d, err := time.ParseDuration(strings.TrimSpace(section.Timeout))
		if err != nil {
			return cfg, "", fmt.Errorf("invalid tmux.timeout %q: %w", section.Timeout, err)
		}
		cfg.Timeout = d
	}
	if strings.TrimSpace(section.Separator) != "" {
		cfg.Separator = section.Separator
	}
	if strings.TrimSpace(section.Format) != "" {
		cfg.Format = strings.TrimSpace(section.Format)
	}
	if strings.TrimSpace(section.CacheTTL) != "" {
		raw := strings.TrimSpace(section.CacheTTL)
		if raw == "0" {
			cfg.CacheTTL = 0
		} else {
			d, err := time.ParseDuration(raw)
			if err != nil {
				return cfg, "", fmt.Errorf("invalid tmux.cache_ttl %q: %w", raw, err)
			}
			cfg.CacheTTL = d
		}
	}
	if section.Thresholds.Yellow != nil {
		cfg.Thresholds.Yellow = *section.Thresholds.Yellow
	}
	if section.Thresholds.Red != nil {
		cfg.Thresholds.Red = *section.Thresholds.Red
	}
	if len(section.Labels) > 0 {
		for k, v := range section.Labels {
			key := strings.TrimSpace(k)
			value := strings.TrimSpace(v)
			if key == "" || value == "" {
				continue
			}
			cfg.Labels[key] = value
		}
	}
	if strings.TrimSpace(section.Colors.Green) != "" {
		cfg.Colors.Green = strings.TrimSpace(section.Colors.Green)
	}
	if strings.TrimSpace(section.Colors.Yellow) != "" {
		cfg.Colors.Yellow = strings.TrimSpace(section.Colors.Yellow)
	}
	if strings.TrimSpace(section.Colors.Red) != "" {
		cfg.Colors.Red = strings.TrimSpace(section.Colors.Red)
	}
	if strings.TrimSpace(section.Colors.Dim) != "" {
		cfg.Colors.Dim = strings.TrimSpace(section.Colors.Dim)
	}
	if strings.TrimSpace(section.Colors.Sep) != "" {
		cfg.Colors.Sep = strings.TrimSpace(section.Colors.Sep)
	}

	if len(cfg.Segments) == 0 {
		return cfg, "", fmt.Errorf("tmux.segments cannot be empty")
	}

	return cfg, path, nil
}

func parseSegmentSpecs(items []string) ([]tmuxSegmentSpec, error) {
	segments := make([]tmuxSegmentSpec, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		parts := strings.SplitN(trimmed, ":", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid tmux segment %q (expected provider:window)", trimmed)
		}
		provider := strings.TrimSpace(parts[0])
		window := strings.TrimSpace(parts[1])
		if provider == "" || window == "" {
			return nil, fmt.Errorf("invalid tmux segment %q (empty provider or window)", trimmed)
		}
		segments = append(segments, tmuxSegmentSpec{Provider: provider, Window: window})
	}
	if len(segments) == 0 {
		return nil, fmt.Errorf("tmux.segments cannot be empty")
	}
	return segments, nil
}

func providerIDsFromSpecs(specs []tmuxSegmentSpec) []string {
	seen := make(map[string]struct{}, len(specs))
	ids := make([]string, 0, len(specs))
	for _, spec := range specs {
		if _, ok := seen[spec.Provider]; ok {
			continue
		}
		seen[spec.Provider] = struct{}{}
		ids = append(ids, spec.Provider)
	}
	return ids
}

func formatSegmentSpecs(specs []tmuxSegmentSpec) []string {
	out := make([]string, 0, len(specs))
	for _, spec := range specs {
		out = append(out, spec.Provider+":"+spec.Window)
	}
	return out
}

func chooseLegacyWindowForProvider(provider string, windows []string) string {
	preferred := string(usage.WindowRolling5H)
	switch provider {
	case "copilot":
		preferred = string(usage.WindowPremiumMonthly)
	case "gemini":
		preferred = string(usage.WindowDaily)
	}

	for _, window := range windows {
		if window == preferred {
			return window
		}
	}

	return windows[0]
}

func discoverTmuxConfigPath() (string, bool, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", false, err
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", false, err
	}

	xdgHome := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
	if xdgHome == "" {
		xdgHome = filepath.Join(home, ".config")
	}

	candidates := []string{
		filepath.Join(cwd, ".coding-agents-meter.toml"),
		filepath.Join(xdgHome, "coding-agents-meter", "config.toml"),
		filepath.Join(xdgHome, "coding-agents-meter.toml"),
		filepath.Join(home, ".coding-agents-meter.toml"),
		filepath.Join(home, ".config", "coding-agents-meter.toml"),
		filepath.Join(home, ".config", "coding-agents-meter", "config.toml"),
	}

	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			return candidate, true, nil
		}
		if err != nil && !os.IsNotExist(err) {
			return "", false, err
		}
	}

	return "", false, nil
}

func normalizeList(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func resolveTmuxFormat(flagValue string, configValue string) string {
	v := strings.TrimSpace(flagValue)
	if v == "" {
		v = strings.TrimSpace(configValue)
	}
	if v == "" {
		v = "auto"
	}

	switch v {
	case "auto", "tmux", "plain":
		return v
	default:
		return ""
	}
}

func buildTmuxSegments(report usage.Report, cfg tmuxConfig) []tmuxSegment {
	byProvider := make(map[string]usage.ProviderSnapshot, len(report.Providers))
	for _, provider := range report.Providers {
		byProvider[provider.ID] = provider
	}

	providerCounts := make(map[string]int, len(cfg.Segments))
	for _, spec := range cfg.Segments {
		providerCounts[spec.Provider]++
	}

	segments := make([]tmuxSegment, 0, len(cfg.Segments))
	for _, spec := range cfg.Segments {
		label := defaultSegmentLabel(spec, cfg, providerCounts[spec.Provider] > 1)

		segment := tmuxSegment{Label: label}
		snapshot, ok := byProvider[spec.Provider]
		if !ok {
			segments = append(segments, segment)
			continue
		}

		window, found := firstWindow(snapshot.Windows, spec.Window)
		if found {
			segment.Used = window.UsedPercent
			segment.Seconds = window.TimeLeftSeconds
		}

		segments = append(segments, segment)
	}

	return segments
}

func defaultSegmentLabel(spec tmuxSegmentSpec, cfg tmuxConfig, duplicateProvider bool) string {
	segmentKey := spec.Provider + ":" + spec.Window
	if value, ok := cfg.Labels[segmentKey]; ok && strings.TrimSpace(value) != "" {
		return value
	}

	label := spec.Provider
	if value, ok := cfg.Labels[spec.Provider]; ok && strings.TrimSpace(value) != "" {
		label = value
	}

	if duplicateProvider {
		label += " " + spec.Window
	}

	return label
}

func firstWindow(windows []usage.UsageWindow, wanted string) (usage.UsageWindow, bool) {
	for _, window := range windows {
		id := string(window.Window)
		if id == wanted || strings.HasPrefix(id, wanted+":") {
			return window, true
		}
	}
	return usage.UsageWindow{}, false
}

func renderPlainTmuxSegments(segments []tmuxSegment, cfg tmuxConfig) string {
	parts := make([]string, 0, len(segments))
	for _, segment := range segments {
		if segment.Used == nil {
			parts = append(parts, segment.Label+" --")
			continue
		}

		part := segment.Label + " " + formatCompactPercent(*segment.Used) + "%"
		if *segment.Used >= cfg.Thresholds.Yellow {
			part += " (" + formatCompactDuration(segment.Seconds) + ")"
		}
		parts = append(parts, part)
	}

	return strings.Join(parts, cfg.Separator)
}

func renderTmuxSegments(segments []tmuxSegment, cfg tmuxConfig) string {
	parts := make([]string, 0, len(segments))
	for _, segment := range segments {
		if segment.Used == nil {
			parts = append(parts, fmt.Sprintf("#[fg=%s]%s --", cfg.Colors.Dim, segment.Label))
			continue
		}

		color := cfg.Colors.Green
		if *segment.Used >= cfg.Thresholds.Red {
			color = cfg.Colors.Red
		} else if *segment.Used >= cfg.Thresholds.Yellow {
			color = cfg.Colors.Yellow
		}

		part := fmt.Sprintf("#[fg=%s]%s %s%%", color, segment.Label, formatCompactPercent(*segment.Used))
		if *segment.Used >= cfg.Thresholds.Yellow {
			part += fmt.Sprintf(" #[fg=%s](%s)", cfg.Colors.Dim, formatCompactDuration(segment.Seconds))
		}
		parts = append(parts, part)
	}

	separator := fmt.Sprintf("#[fg=%s]%s", cfg.Colors.Sep, cfg.Separator)
	return strings.Join(parts, separator)
}

func formatCompactPercent(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%.1f", v)
}

func formatCompactDuration(seconds *int64) string {
	if seconds == nil {
		return "--"
	}

	s := *seconds
	if s < 0 {
		s = 0
	}

	d := s / 86400
	h := (s % 86400) / 3600
	m := (s % 3600) / 60

	if d > 0 {
		return fmt.Sprintf("%dd%dh", d, h)
	}
	if h > 0 {
		return fmt.Sprintf("%dh%dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

func printTmuxUsage() {
	fmt.Fprintln(os.Stderr, "Usage: coding-agents-meter tmux [--format auto|tmux|plain] [--cache <ttl>] [--print-config]")
}

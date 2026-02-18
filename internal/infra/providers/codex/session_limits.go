package codex

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"aiusage/internal/domain/usage"
)

type sessionLine struct {
	Type    string `json:"type"`
	Payload struct {
		Type       string `json:"type"`
		RateLimits struct {
			Primary   rateLimitWindow `json:"primary"`
			Secondary rateLimitWindow `json:"secondary"`
		} `json:"rate_limits"`
	} `json:"payload"`
}

type rateLimitWindow struct {
	UsedPercent   *float64 `json:"used_percent"`
	WindowMinutes *int64   `json:"window_minutes"`
	ResetsAt      *int64   `json:"resets_at"`
}

func ExtractLatestSessionWindows(now time.Time, loc *time.Location) ([]usage.UsageWindow, error) {
	latest, err := latestCodexSessionFile()
	if err != nil {
		return nil, err
	}

	file, err := os.Open(latest)
	if err != nil {
		return nil, fmt.Errorf("open codex session file: %w", err)
	}
	defer file.Close()

	var lastLine sessionLine
	found := false

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lineText := strings.TrimSpace(scanner.Text())
		if lineText == "" {
			continue
		}

		var line sessionLine
		if err := json.Unmarshal([]byte(lineText), &line); err != nil {
			continue
		}

		if line.Type == "event_msg" && line.Payload.Type == "token_count" {
			lastLine = line
			found = true
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan codex session file: %w", err)
	}

	if !found {
		return nil, fmt.Errorf("no token_count rate limits found in codex session")
	}

	windows := make([]usage.UsageWindow, 0, 2)
	if primaryWindow, err := windowFromRateLimit(lastLine.Payload.RateLimits.Primary, now, loc); err == nil {
		primaryWindow.Window = usage.WindowRolling5H
		windows = append(windows, primaryWindow)
	}

	if secondaryWindow, err := windowFromRateLimit(lastLine.Payload.RateLimits.Secondary, now, loc); err == nil {
		secondaryWindow.Window = usage.WindowWeekly
		windows = append(windows, secondaryWindow)
	}

	if len(windows) == 0 {
		return nil, fmt.Errorf("no usable primary/secondary codex limits in session")
	}

	return windows, nil
}

func latestCodexSessionFile() (string, error) {
	home := os.Getenv("CODEX_HOME")
	if strings.TrimSpace(home) == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		home = filepath.Join(userHome, ".codex")
	}

	sessionsRoot := filepath.Join(home, "sessions")

	var latestPath string
	var latestTime time.Time

	walkErr := filepath.WalkDir(sessionsRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() || filepath.Ext(path) != ".jsonl" {
			return nil
		}

		info, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}

		if latestPath == "" || info.ModTime().After(latestTime) {
			latestPath = path
			latestTime = info.ModTime()
		}

		return nil
	})
	if walkErr != nil {
		return "", fmt.Errorf("walk codex sessions: %w", walkErr)
	}

	if latestPath == "" {
		return "", fmt.Errorf("no codex session jsonl found under %s", sessionsRoot)
	}

	return latestPath, nil
}

func windowFromRateLimit(limit rateLimitWindow, now time.Time, loc *time.Location) (usage.UsageWindow, error) {
	if limit.UsedPercent == nil || limit.ResetsAt == nil {
		return usage.UsageWindow{}, fmt.Errorf("missing used_percent or resets_at")
	}

	resetAt := time.Unix(*limit.ResetsAt, 0)
	if loc != nil {
		resetAt = resetAt.In(loc)
	}

	window, err := usage.KnownWindowFromUsed("", *limit.UsedPercent, resetAt, now, usage.SourceCLIStatus, usage.ConfidenceHigh)
	if err != nil {
		return usage.UsageWindow{}, err
	}

	if limit.WindowMinutes != nil {
		excerpt := fmt.Sprintf("window_minutes=%d", *limit.WindowMinutes)
		window.RawExcerpt = usage.StringPtr(excerpt)
	}

	return window, nil
}

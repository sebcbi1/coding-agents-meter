package runner

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func RunScriptedSession(ctx context.Context, name string, args []string, commands []string) (string, error) {
	transcript, err := os.CreateTemp("", "coding-agents-meter-pty-*.log")
	if err != nil {
		return "", fmt.Errorf("create transcript file: %w", err)
	}
	transcriptPath := transcript.Name()
	_ = transcript.Close()
	defer os.Remove(transcriptPath)

	scriptArgs := append([]string{"-q", transcriptPath, name}, args...)
	cmd := exec.CommandContext(ctx, "script", scriptArgs...)

	input := strings.Join(commands, "\n") + "\n"
	cmd.Stdin = strings.NewReader(input)

	combinedOutput, runErr := cmd.CombinedOutput()

	bytes, readErr := os.ReadFile(transcriptPath)
	if readErr != nil {
		text := strings.TrimSpace(string(combinedOutput))
		if runErr != nil {
			return text, fmt.Errorf("run scripted session: %w", runErr)
		}
		return text, fmt.Errorf("read transcript: %w", readErr)
	}

	text := string(bytes)
	if runErr != nil {
		if strings.TrimSpace(text) == "" {
			text = string(combinedOutput)
		}
		return text, fmt.Errorf("run scripted session: %w", runErr)
	}

	return text, nil
}

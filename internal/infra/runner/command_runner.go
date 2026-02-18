package runner

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

type OSCommandRunner struct{}

func (OSCommandRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	output, err := cmd.CombinedOutput()
	text := string(output)

	if err != nil {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			return text, fmt.Errorf("run command %q: %w", name, err)
		}
		return text, fmt.Errorf("run command %q: %w: %s", name, err, trimmed)
	}

	return text, nil
}

type StubCommandRunner struct {
	Output string
	Err    error
}

func (s StubCommandRunner) Run(context.Context, string, ...string) (string, error) {
	return s.Output, s.Err
}

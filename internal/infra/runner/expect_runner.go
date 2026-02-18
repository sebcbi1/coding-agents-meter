package runner

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func RunExpectSession(
	ctx context.Context,
	name string,
	args []string,
	readyPattern string,
	resultPattern string,
	command string,
	quitCommand string,
) (string, error) {
	timeoutSeconds := expectTimeoutFromContext(ctx)
	commandList := buildExpectList(append([]string{name}, args...))

	script := fmt.Sprintf(`set timeout 1
set cmd [list %s]
spawn -noecho {*}$cmd
set ready 0
for {set i 0} {$i < %d} {incr i} {
    expect {
        -re {%s} {
            set ready 1
            send -- "%s\r"
            break
        }
        timeout {}
        eof { exit 125 }
    }
}
if {!$ready} {
    exit 124
}

set found 0
for {set i 0} {$i < %d} {incr i} {
    expect {
        -re {%s} {
            set found 1
            break
        }
        timeout {}
        eof { break }
    }
}

send -- "%s\r"
expect eof
`, commandList, timeoutSeconds, readyPattern, escapeExpectSend(command), timeoutSeconds, resultPattern, escapeExpectSend(quitCommand))

	cmd := exec.CommandContext(ctx, "expect", "-c", script)
	output, err := cmd.CombinedOutput()
	text := string(output)

	if err != nil {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			return text, fmt.Errorf("run expect session: %w", err)
		}
		return text, fmt.Errorf("run expect session: %w: %s", err, trimmed)
	}

	return text, nil
}

func RunExpectClaudeUsage(ctx context.Context) (string, error) {
	timeoutSeconds := expectTimeoutFromContext(ctx)

	script := fmt.Sprintf(`set timeout 1
spawn -noecho claude /usage
set found 0
for {set i 0} {$i < %d} {incr i} {
    expect {
        -re {(?i)(Current session|Current week|Extra usage|Esc to cancel)} {
            set found 1
            break
        }
        -re {(?i)(-- INSERT --|❯)} {
            send -- "\r"
        }
        timeout {}
        eof { break }
    }
}

if {!$found} {
    exit 124
}

send -- "\033"
after 120
send -- "\003"
after 120
send -- "\003"
expect eof
`, timeoutSeconds)

	cmd := exec.CommandContext(ctx, "expect", "-c", script)
	output, err := cmd.CombinedOutput()
	text := string(output)

	if err != nil {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			return text, fmt.Errorf("run claude usage expect session: %w", err)
		}
		return text, fmt.Errorf("run claude usage expect session: %w: %s", err, trimmed)
	}

	return text, nil
}

func RunExpectGeminiStats(ctx context.Context) (string, error) {
	timeoutSeconds := expectTimeoutFromContext(ctx)

	script := fmt.Sprintf(`set timeout 1
spawn -noecho gemini
set ready 0
for {set i 0} {$i < %d} {incr i} {
	 expect {
		 -re {(?i)(Ready|> |/model|context left|NORMAL mode|Press 'Esc')} {
			 set ready 1
			 break
		 }
		 timeout {}
		 eof { break }
	 }
}

if {!$ready} {
	exit 124
}

send -- "/stats session\r"

set found 0
for {set i 0} {$i < %d} {incr i} {
	 expect {
		 -re {(?i)(Session Stats|Model Usage|Usage left|Resets in|reset daily)} {
			 set found 1
			 break
		 }
		 timeout {}
		 eof { break }
	 }
}

if {!$found} {
	exit 124
}

send -- "\003"
after 120
send -- "\003"
expect eof
`, timeoutSeconds, timeoutSeconds)

	cmd := exec.CommandContext(ctx, "expect", "-c", script)
	output, err := cmd.CombinedOutput()
	text := string(output)

	if err != nil {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			return text, fmt.Errorf("run gemini stats expect session: %w", err)
		}
		return text, fmt.Errorf("run gemini stats expect session: %w: %s", err, trimmed)
	}

	return text, nil
}

func expectTimeoutFromContext(ctx context.Context) int {
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining < time.Second {
			return 1
		}
		seconds := int(remaining.Seconds())
		if seconds > 10 {
			return 10
		}
		return seconds
	}

	return 10
}

func escapeExpectSend(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "\"", "\\\"")
	return value
}

func buildExpectList(parts []string) string {
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		quoted = append(quoted, strconv.Quote(part))
	}
	return strings.Join(quoted, " ")
}

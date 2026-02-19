# coding-agents-meter

[![Tests](https://github.com/sebcbi1/coding-agents-meter/actions/workflows/tests.yml/badge.svg)](https://github.com/sebcbi1/coding-agents-meter/actions/workflows/tests.yml)

`coding-agents-meter` gives developers a single command to monitor subscription usage across multiple AI coding assistants.
It aggregates live data from Claude Code, Codex, Copilot, Gemini, and others into a unified view — no context switching, no manual checking.
Output is available as a text table for interactive use, stable JSON for scripting and automation, and a compact tmux status segment for continuous visibility.
All data is collected locally with no telemetry or external services.

Supported providers:

- `claude-code`
- `codex`
- `gemini`
- `copilot`
- `minimax`
- `z-ai`

MVP outputs:

- text table (default)
- JSON (`schema_version: 1.0`)

Core normalized metrics:

- `used_percent`
- `time_left_seconds`
- `reset_at`

## Commands

`status` is the default command when no subcommand is provided.

```bash
coding-agents-meter
coding-agents-meter status
coding-agents-meter status --provider claude-code
coding-agents-meter status --provider codex,gemini --window rolling_5h,weekly
coding-agents-meter status --format json
coding-agents-meter status --timezone Europe/Sofia
coding-agents-meter status --timeout 10s
coding-agents-meter doctor
coding-agents-meter tmux
```

## Build

```bash
make
# or
make build

# cross-compile (macOS/linux/windows x86,x86_64,arm64)
make all
```

This builds the CLI to `dist/coding-agents-meter`.
`make all` writes cross-platform binaries to `dist/`.

## Status Flags

- `--provider <id[,id...]>`
- `--format text|json` (default `text`)
- `--window <id[,id...]>`
- `--timezone <IANA TZ>` (default local)
- `--timeout <duration>`

## Example Text Output

```text
PROVIDER     WINDOW       USED  LEFT  RESETS IN  RESET AT                    STATUS
codex        rolling_5h    7%   93%   1h32m      2026-02-17T15:22:00+02:00   ok
codex        weekly        9%   91%   5d23h      2026-02-23T14:26:00+02:00   ok
claude-code  rolling_5h    0%  100%   2h11m      2026-02-17T16:00:00+02:00   ok
claude-code  weekly        0%  100%   6d21h      2026-02-24T11:00:00+02:00   ok
gemini       daily         0%  100%   24h        2026-02-18T14:40:00+02:00   ok
```

## Example JSON Output

```json
{
  "schema_version": "1.0",
  "generated_at": "2026-02-17T14:40:00+02:00",
  "timezone": "Europe/Sofia",
  "providers": [
    {
      "id": "codex",
      "status": "ok",
      "windows": [
        {
          "window": "rolling_5h",
          "used_percent": 7,
          "left_percent": 93,
          "reset_at": "2026-02-17T15:22:00+02:00",
          "time_left_seconds": 2520,
          "status": "ok",
          "source": "cli_status",
          "confidence": "high"
        }
      ]
    }
  ]
}
```

## Docs

- Provider capabilities and setup: `docs/providers.md`
- JSON contract: `docs/json-schema.md`
- Normalization rules: `docs/normalization.md`
- Troubleshooting: `docs/troubleshooting.md`

## Tmux

Use in `~/.tmux.conf`:

```tmux
set -ga status-right "#(coding-agents-meter tmux)"
```

Optional config discovery order (first match wins):

- `.coding-agents-meter.toml` (current working directory)
- `$XDG_CONFIG_HOME/coding-agents-meter/config.toml`
- `$XDG_CONFIG_HOME/coding-agents-meter.toml`
- `~/.coding-agents-meter.toml`

`tmux` command defaults:

- segments: `claude-code:rolling_5h,codex:rolling_5h,copilot:monthly`
- timeout: `5s`
- thresholds: yellow `50`, red `80`

Supported flags:

- `coding-agents-meter tmux --format auto|tmux|plain`
- `coding-agents-meter tmux --cache <ttl>` — override cache TTL (e.g. `--cache 2m`, `--cache 0` to disable)
- `coding-agents-meter tmux --print-config`

### Caching

`coding-agents-meter tmux` caches its output in the OS temp directory (`/tmp` on Linux/macOS) to avoid spawning provider CLIs on every tmux refresh.

- Default TTL: **5 minutes**
- Cache file: `$TMPDIR/coding-agents-meter-tmux-<segment-key>.cache`
- Set `cache_ttl = "0"` in config or `--cache 0` to disable

Example config:

```toml
[tmux]
segments = ["claude-code:rolling_5h", "claude-code:weekly", "codex:weekly", "copilot:monthly"]
timeout = "5s"
separator = " | "
cache_ttl = "5m"

[tmux.thresholds]
yellow = 50
red = 80

[tmux.labels]
"claude-code" = "claude"

[tmux.colors]
green = "#{@thm_green}"
yellow = "#{@thm_yellow}"
red = "#{@thm_red}"
dim = "#{@thm_overlay_1}"
sep = "#{@thm_overlay_0}"
```

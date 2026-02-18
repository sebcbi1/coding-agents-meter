# Provider Capabilities and Setup

This document defines how each provider is interpreted in `coding-agents-meter`.

## MVP Provider Matrix

| Provider ID   | Source Surface                            | Native Windows Seen               | Canonical Mapping                                                        |
| ------------- | ----------------------------------------- | --------------------------------- | ------------------------------------------------------------------------ |
| `claude-code` | Claude Code usage screen                  | current session, current week     | `current session -> rolling_5h`, `current week -> weekly`                |
| `codex`       | Codex `/status`                           | 5h limit, weekly limit            | `5h limit -> rolling_5h`, `weekly limit -> weekly`                       |
| `gemini`      | Gemini `/stats session`                   | daily reset usage left per model  | `daily -> daily`, required windows emitted as `unknown` when unavailable |
| `copilot`     | GitHub Copilot `/copilot_internal/user`   | premium monthly interactions      | `premium interactions -> monthly`                                        |
| `minimax`     | MiniMax Coding Plan `coding_plan/remains` | rolling 5h prompt remains         | `5h remains -> rolling_5h`                                               |
| `z-ai`        | Z.AI quota endpoint `quota/limit`         | 5h token usage, monthly MCP usage | `TOKENS_LIMIT -> rolling_5h`, `TIME_LIMIT -> monthly`                    |

## Authentication Prerequisites

- `claude-code`: active Claude plan with Claude Code access and valid CLI login.
- `codex`: valid OpenAI/Codex login in CLI context (or supported API-key mode when implemented).
- `gemini`: logged in with supported Google account or configured API key.
- `copilot`: valid GitHub token via `GH_TOKEN`/`GITHUB_TOKEN` or `gh auth login`.
- `minimax`: valid MiniMax coding token (`MINIMAX_API_KEY`) and usually `MINIMAX_GROUP_ID`.
- `z-ai`: valid Z.AI coding token (`ZAI_API_KEY` or `ANTHROPIC_AUTH_TOKEN`).

If authentication is missing/expired, provider status should surface `auth_error`.

## Manual Verification Commands

Use these to compare provider-native output with normalized app output.

```bash
# app output
coding-agents-meter status --format json

# provider-native checks (interactive)
claude
# then run /usage

codex
# then run /status

gemini
# then run /stats session
```

## Required Canonical Windows

`coding-agents-meter` always models these windows in JSON:

- `rolling_5h`
- `weekly`

If a provider does not expose a required window, that window is emitted with:

- `status: "unknown"`
- `reason`
- null values for unresolved metrics

## Provider Details

## `claude-code`

Expected values from provider UI/CLI output:

- `Current session ... X% used ... Resets ...`
- `Current week (all models) ... X% used ... Resets ...`

Normalization:

- `Current session` maps to `rolling_5h`
- `Current week (all models)` maps to `weekly`
- source percent is typically `% used`

Known constraints:

- reset format may include explicit timezone (preferred)

## `codex`

Expected values from provider output:

- `5h limit: ... X% left (resets HH:MM)`
- `Weekly limit: ... X% left (resets ...)`

Normalization:

- `% left` is converted to `% used` using `used = 100 - left`
- `5h limit` maps to `rolling_5h`
- `Weekly limit` maps to `weekly`

Known constraints:

- reset times may be terse and require timezone defaults

## `gemini`

Expected values from provider output:

- model rows with `Usage left` and `Resets in 24h`
- statement indicating usage resets daily

Normalization:

- `% left` converted to `% used`
- emit `daily` as provider-native window
- emit required canonical windows as `unknown` when absent

Known constraints:

- no direct `rolling_5h` or `weekly` subscription window in current CLI output
- output can be model-row based instead of single provider row

## Source and Confidence Policy

- `source` values:
  - `cli_status`: direct parsed provider status command output
  - `cli_usage`: direct parsed provider usage view output
  - `none`: no usable source for that window
- `confidence` values:
  - `high`: direct and unambiguous parsed value
  - `medium`: parsed with safe assumptions (for example timezone fallback)
  - `low`: unknown or weakly inferable data

## Extending to New Providers

When adding a provider:

1. Create adapter under `internal/infra/providers/<provider>/`.
2. Define window mapping in adapter docs and tests.
3. Add fixtures for both happy path and parse failures.
4. Update this file and JSON schema examples if new native windows appear.

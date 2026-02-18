# Troubleshooting

This guide covers common issues when collecting and normalizing provider usage data.

## Quick Checks

Run:

```bash
coding-agents-meter doctor
```

Then verify provider surfaces manually:

- Claude Code: open usage view and confirm session/week values are visible.
- Codex: run `/status` and confirm `5h limit` and `Weekly limit` are shown.
- Gemini CLI: run `/stats session` and confirm usage rows and reset info are shown.

## Common Issues

## 1) All providers show `unknown`

Possible causes:
- not authenticated in provider tools
- provider CLI unavailable in PATH
- provider output format changed

What to do:
- authenticate in each provider CLI
- confirm commands work manually in the same shell profile
- rerun with provider filtering to isolate one provider at a time

## 2) Codex values look inverted

Symptom:
- Codex reports `% left`, while dashboard expectation is `% used`

Behavior:
- `coding-agents-meter` converts with `used = 100 - left`

Example:
- `93% left` becomes `7% used`

## 3) Reset countdown seems wrong

Possible causes:
- timezone mismatch
- ambiguous reset string from provider

What to do:

```bash
coding-agents-meter status --timezone Europe/Sofia
```

Check that provider reset timestamps and CLI timezone agree.

## 4) Weekly window missing for a provider

Expected behavior:
- required windows remain in output but appear as `unknown` with reason

Why:
- provider may not expose weekly limits in current CLI output

## 5) Partial success with non-zero exit

Expected behavior:
- output still includes successful providers
- process exits with code `1`

This is by design for script safety.

## Error Kinds

| Kind | Meaning | Typical fix |
|---|---|---|
| `auth_error` | Missing/invalid auth | Re-auth in provider CLI |
| `command_error` | Provider command failed | Check command availability and environment |
| `timeout_error` | Provider collection timed out | Increase `--timeout`, check network/system load |
| `parse_error` | Output unparseable | Update parser fixtures/rules for new provider format |
| `unsupported_window` | Provider lacks requested window | Accept `unknown` or query a supported window |
| `config_error` | Invalid args/config | Correct CLI flags/config values |

## Exit Codes

| Exit code | Meaning |
|---|---|
| `0` | all requested providers succeeded |
| `1` | partial success (some providers failed/unknown) |
| `2` | total failure (no provider data) |
| `3` | invalid config/arguments |

## Debugging Recommendations

- Start with one provider:

```bash
coding-agents-meter status --provider codex --format json
```

- Narrow to one window:

```bash
coding-agents-meter status --provider claude-code --window rolling_5h --format json
```

- Compare provider-native screen output with normalized JSON fields.

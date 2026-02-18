# Normalization Rules

This document defines how provider-specific usage output is converted to normalized fields.

## Canonical Outputs

For each provider window, normalize to:
- `used_percent`
- `left_percent`
- `reset_at` (RFC3339)
- `time_left_seconds`

## Percent Conversion

## Rule A: Source provides `% used`

If source reports `X% used`:
- `used_percent = X`
- `left_percent = 100 - X`

## Rule B: Source provides `% left`

If source reports `X% left`:
- `left_percent = X`
- `used_percent = 100 - X`

Examples:
- `93% left -> used_percent = 7`
- `91% left -> used_percent = 9`
- `0% used -> used_percent = 0`
- `100.0% left -> used_percent = 0`

## Validation

- Percent inputs must be clamped or rejected by policy if out of range.
- Preferred behavior: mark window `unknown` with reason on invalid parsed values.

## Time Normalization

## Absolute reset timestamps

When source includes a concrete reset time:
- parse to `reset_at`
- compute `time_left_seconds = max(0, reset_at - now)`

Examples:
- `resets 15:22`
- `Resets Feb 24, 11am (Europe/Sofia)`

## Relative reset durations

When source includes relative duration:
- parse duration (`24h`, `90m`, ...)
- set `time_left_seconds = duration_seconds`
- set `reset_at = now + duration`

Example:
- `Resets in 24h`

## Timezone Precedence

Use this precedence order:
1. Explicit timezone in provider output
2. `--timezone` CLI flag
3. System local timezone

All outputs should be consistent with the selected/effective timezone.

## Unknown Semantics

A window must be marked `unknown` if any required metric cannot be reliably obtained.

Set:
- `status = "unknown"`
- `reason` (required in practice)
- `used_percent = null`
- `left_percent = null`
- `reset_at = null`
- `time_left_seconds = null`

Never infer unsupported windows from other windows.

## Window Mapping Rules (MVP)

- Claude `Current session` -> `rolling_5h`
- Claude `Current week` -> `weekly`
- Codex `5h limit` -> `rolling_5h`
- Codex `Weekly limit` -> `weekly`
- Gemini daily stats -> `daily` native window
- Required canonical windows not provided by source -> `unknown`

## Rounding and Display

- JSON should preserve parsed numeric precision where practical.
- Text output may round for readability, but must not invert ordering or hide near-limit states.
- Time display in text uses compact human format (`1h32m`, `5d23h`), while JSON uses seconds + absolute timestamp.

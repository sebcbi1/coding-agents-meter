# JSON Schema Contract (`schema_version: 1.0`)

This document defines the machine-readable output contract for `coding-agents-meter status --format json`.

## Top-Level Object

| Field | Type | Required | Nullable | Description |
|---|---|---|---|---|
| `schema_version` | string | yes | no | Output schema version. MVP is `"1.0"`. |
| `generated_at` | string (RFC3339) | yes | no | Generation timestamp. |
| `timezone` | string | yes | no | Effective IANA timezone used for interpretation and display. |
| `providers` | array of ProviderResult | yes | no | Provider results list (may include partial failures). |

## ProviderResult

| Field | Type | Required | Nullable | Description |
|---|---|---|---|---|
| `id` | string | yes | no | Provider ID (`claude-code`, `codex`, `gemini`, ...). |
| `status` | enum | yes | no | Provider-level status (`ok`, `partial`, `error`, `unknown`). |
| `windows` | array of WindowUsage | yes | no | Window metrics for the provider. |
| `error` | object | no | yes | Optional provider-level error summary for failures. |

### Provider Error Object

| Field | Type | Required | Nullable | Description |
|---|---|---|---|---|
| `kind` | enum | yes | no | `auth_error`, `command_error`, `timeout_error`, `parse_error`, `config_error`. |
| `message` | string | yes | no | Human-readable summary. |

## WindowUsage

| Field | Type | Required | Nullable | Description |
|---|---|---|---|---|
| `window` | enum/string | yes | no | Canonical or native window ID. |
| `used_percent` | number | yes | yes | Percent consumed (`0..100`) when known. |
| `left_percent` | number | yes | yes | Percent remaining (`0..100`) when known. |
| `reset_at` | string (RFC3339) | yes | yes | Absolute reset time when known. |
| `time_left_seconds` | integer | yes | yes | Seconds until reset when known. |
| `status` | enum | yes | no | `ok` or `unknown` (MVP). |
| `reason` | string | no | yes | Required in practice for `unknown`. |
| `source` | enum | yes | no | `cli_status`, `cli_usage`, `none`. |
| `confidence` | enum | yes | no | `high`, `medium`, `low`. |
| `raw_excerpt` | string | no | yes | Optional parsed snippet for debugging. |

## Enums

## Canonical `window` values

- `rolling_3h`
- `rolling_5h`
- `weekly`

Provider-native values allowed in addition:
- `daily`
- other future documented values

## `status` values

Provider-level:
- `ok`
- `partial`
- `error`
- `unknown`

Window-level:
- `ok`
- `unknown`

## `source` values

- `cli_status`
- `cli_usage`
- `none`

## `confidence` values

- `high`
- `medium`
- `low`

## Nullability Rules

- Known window:
  - `used_percent`, `left_percent`, `reset_at`, `time_left_seconds` must be non-null.
- Unknown window:
  - `used_percent`, `left_percent`, `reset_at`, `time_left_seconds` must be null.
  - `reason` should be present and actionable.

## Unknown Window Example

```json
{
  "window": "rolling_3h",
  "used_percent": null,
  "left_percent": null,
  "reset_at": null,
  "time_left_seconds": null,
  "status": "unknown",
  "reason": "provider does not expose this window",
  "source": "none",
  "confidence": "low"
}
```

## Compatibility Rules

- `1.x` guarantees:
  - required keys remain present
  - canonical windows remain in output shape
  - unknown semantics remain stable
- Non-breaking changes:
  - add optional fields
  - add provider-native windows
  - add enum values with documented behavior
- Breaking changes require major schema bump and migration notes.

# Observability

This part defines the privacy boundaries, collapse placeholders, and operational invariants for Nicely's local log and outbound telemetry channels.
[D085](../../explanation/decisions/D085-logging-and-telemetry.md) records the design decision and the rollout plan.

## Channels

Nicely separates local diagnostic logging from outbound product telemetry.
Both channels observe invocations once at the final decided outcome in `internal/cli/`.

- Local log (`log`) writes structured invocation metadata under `$XDG_STATE_HOME/nicely/logs/` and stays enabled when `DO_NOT_TRACK` is set
- Outbound telemetry (`telemetry`) queues pseudonymous invocation events under `$XDG_STATE_HOME/nicely/telemetry/` and honors `DO_NOT_TRACK`, `NCLY_NO_TELEMETRY=1`, config files, CI detection, and dev-build guards
- Passive observation failures never alter stdout, stderr, or the exit code of a command

## Data boundaries

Neither channel records API keys, keychain values, raw stdin or stdout payloads, arbitrary flag values, positional arguments, or free-text stderr excerpts.
Custom providers and unrecognized commands fail closed on export and in outbound telemetry.

- Custom provider identifiers collapse to `custom`, and their `command_path`, `flag_names`, and `run_id` are omitted
- Non-core error and warning codes from custom providers collapse to the placeholders in [Codes](#codes)
- Official provider allowlists compile from `providers/*/manifest.toml` and core's synthesized check identifiers

## Codes

These placeholders appear only in scrubbed log reports and outbound telemetry payloads.
They never appear in a command's runtime error or warning envelope, so they stay outside [Error codes](error-codes.md).

| Code | Meaning |
|---|---|
| `CUSTOM_ERROR` | Collapse placeholder for any non-core error code or batch item error code emitted by a custom or non-allowlisted provider |
| `CUSTOM_WARNING` | Collapse placeholder for any non-core warning code emitted by a custom or non-allowlisted provider |

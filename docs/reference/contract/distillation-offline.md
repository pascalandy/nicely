# Offline distillation checks

These checks compare [provider records](distillation-records.md) with the manifest, skill and live plan.

## Intake

In `intake.toml`, omit both version fields or set both to integer 1.
Use at least one `[[facts]]` table. Each needs a nonempty `statement` and a `kind`.

- `sourced` requires nonempty `source`, `revision` and `read`
- `inference` and `unknown` forbid those three fields
- Only `unknown` accepts an optional kebab-case `id`

A single path under `sources/` names an inventory location or a regular file saved alongside the frozen sources.
Supplementary experiment captures can postdate the selection. They grant no additional inventory coverage.
Combined citations and annotated references remain subject to review.

Each optional table has required fields.

| Table | Fields |
|---|---|
| `[[experiments]]` | `command` and `result` |
| `[[env_vars]]` | `name` matching `^[A-Z_][A-Z0-9_]*$`, `effect`, and `handling` of `set`, `strip`, `passthrough` or `ignored` |
| `[[disabled_protections]]` | Kebab-case `feature`, `reason` and `flag` |

## Proof states

The offline report counts selected jobs in four ways.

- `expected` counts the frozen selection
- `declared` counts matching tested progress rows. `tested` remains its compatibility alias
- `planned` counts jobs with every required assertion in active cases of `live.json`
- `verified` stays zero offline. Only live execution supplies receipts

In progress evidence, `live.json#<job>` identifies the current job with active assertions.
Use `live:<id>` or a comma-separated list after `live:` to name individual assertions for that job.
Legacy whole-file and file-and-line citations remain readable during migration.

## Plan review

Provider code routes tool calls through its client package.
The manifest audit checks required properties and dry-run schemas.
Each assertion runs its job's declared command.
Review the full plan and count only the selected jobs.
Check structured stdout against the selected mode's schema, including references and branches.
This includes reports with exit 78 and no error code.
The batch envelope also supplies `results`.
Each successful structured read checks at least one field with `Expected.Fields` or `Equal`.
For a successful text read, check a file instead.

Every writing command supporting dry runs needs a successful `--dry-run` assertion with an absent or unchanged output.
A writer's file proof matches its explicit destination when the command declares one positional argument named `output` or an `--output` flag.
For repeated non-variadic flags, use the last value, as in [dispatch](dispatch.md).
For a folder destination, an unchanged fixture inside the folder proves refusal.
Only a command whose normal result declares an array of files, outputs, parts or volumes may use generated names based on that destination. A flag value is not a positional argument. When the command declares no unambiguous output destination, keep the existing file-state rule and do not infer one from the inputs.
A writer with `force` also needs a non-dry-run refusal without `--force`.
Expect exit 2, `CONFIRMATION_REQUIRED`, and an existing fixture with `Exists` and `Same` both true.

Exit 78 without an error code applies only to a report outside dry-run mode. A successful text result checks a file, not JSON fields or `Equal` values. A successful writer includes an expected file.
Every assertion belongs to a job in the provider's progress record, including jobs outside a restricted selection.

The catalog baseline lists existing findings. New findings fail, and the catalog test rejects stale entries.
Remove each entry with its fix. Live verification applies every rule without the baseline.

## Skill examples

Inline `ncly` examples for this provider must name a declared command or group.
A group lists its children. For flags, schemas and error codes, describe a runnable command.

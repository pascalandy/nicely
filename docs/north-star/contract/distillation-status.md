# Distillation status

How does an author know what to do next, whether the request came through the prompt or the skill?

## Equivalent requests

The [official prompt](../../official-provider.md#the-prompt) and the [repository skill](../../../.agents/skills/distill-a-provider/SKILL.md) use the same request fields.
Only the user's words determine the scope and permissions.

Prompt example

```text
Tool: ImageMagick (magick)
Jobs: Convert a JPEG image to WebP
```

Skill example

```text
Use distill-a-provider.
Tool: ImageMagick (magick)
Jobs: Convert a JPEG image to WebP
```

Both requests resolve to this decision for an inventory with one matching job and no internal dependencies.

```json
{
  "tool": "imagemagick",
  "executable": "magick",
  "request": "Convert a JPEG image to WebP",
  "selected": ["jpeg-to-webp"],
  "grants": {
    "dependencies": false,
    "production_read": "",
    "permanent_install": "",
    "publication": ""
  }
}
```

The [inventory](distillation-records.md#inventory) supplies the public name, executable and job IDs.
The [selection](distillation-records.md#selection) preserves the original `Jobs` text and includes required internal jobs.
`Jobs: all` selects every eligible job. A restricted request keeps the other jobs outside the wave.
An ambiguous tool or scope requires clarification before any write.

For a new attempt, an omitted `Consent` denies all [external actions](distillation-attempts.md#independent-grants).
Adding `Consent: install dependencies without sudo in the attempt workspace` to either example changes only `dependencies` to `true`.
Each empty string denies its action. A nonempty string identifies the exact approved target.
Neither example authorizes a permanent installation, push or pull request.

Creation stops on an existing provider. A matching [restart](distillation-attempts.md#identity-and-restart) keeps the saved selection, grants and review count.
Only an explicit refresh compares upstream versions. New jobs remain outside the selection until the user chooses them.

For a tool with no read operation, the first client check uses a free probe without side effects.
If no such probe exists, the author records that limit before the first write.
That write requires a verified disposable target inside the attempt. A production read grant never permits it.

## Status response

`just distill status <tool>` reads the attempt in the working directory.
Use `just distill status <tool> --workspace <absolute-path>` for a saved attempt elsewhere.
Without an attempt, the command reads the provider's versioned records in this checkout.
Those records describe the selection and work remaining. Only an owned attempt can supply verified live evidence.
It returns one JSON object without changing files, permissions, grants or review history.
It performs no network request, live test or installation.
Identical inputs give identical results. Unrelated graph entries have no effect.

The following fields reproduce the [missing-job example](../../../plan/provider-distillation.md#agent-interface).
The command still exists, but its internal password-file job has lost its wave assignment.

```json
{
  "tool": "qpdf",
  "wave": 1,
  "phase": "implementing",
  "expected": 67,
  "tested": 66,
  "missing": ["tuning-password-file"],
  "blocked": [],
  "review_round": 2,
  "ready": false,
  "next": {"job": "tuning-password-file", "action": "restore-job"}
}
```

The same object includes `request`, `selected` and `grants` as defined above.
The example omits those fields to keep the 67 selected IDs out of the listing.

| Field | Meaning |
|---|---|
| `tool`, `wave` | Public name and positive wave ID under consideration |
| `selected`, `expected` | Distinct selected IDs through this wave, including earlier waves, and their count |
| `tested` | Number of those IDs with [current evidence](distillation-verdict.md#live-evidence). Additional rows earn no credit |
| `missing` | Selected IDs with an absent row, lost wave assignment or missing implementation |
| `blocked` | Obstacles with the affected job when applicable, the cause, the responsible actor and the required action |
| `phase` | First unmet [attempt phase](distillation-verdict.md#attempt-phases), subject to the stop and block rules |
| `review_round` | Number of recorded rounds, initially zero. A restart never resets it |
| `ready` | True only when the [final verdict](distillation-verdict.md#final-result) passes |
| `next` | One action with a job ID when applicable. A completed attempt returns `null` |

The [record rules](distillation-records.md#progress-and-completion) distinguish unfinished work from invalid data.
Valid unfinished work returns exit 0 with `ready` set to `false`.
A numeric owner, for example, returns a nonzero exit and a diagnostic with the file, field, job and correction.
An invalid record never produces a successful status.

## Choosing one action

An available dependency precedes its consumer. Otherwise, eligible jobs follow wave order and then the order of the frozen selection.
A blocked job stays visible while independent work continues.
Only sources relevant to the next action belong in its explanation.

The following examples show the changing fields of the response.

A missing key blocks the only remaining job. The human supplies the key and grants access.
No key value appears in the report.

```json
{
  "phase": "blocked",
  "blocked": [{"job": "fetch-report", "obstacle": "missing-key", "actor": "human", "fix": "Store the key and grant access to the report provider."}],
  "ready": false,
  "next": {"job": "fetch-report", "action": "grant-key"}
}
```

If `parse-report` can proceed from a local fixture, the block remains visible.
The next action becomes `{"job":"parse-report","action":"verify-job"}` in the `verifying` phase.

All selected jobs have evidence, but no independent reviewer is available. Waiting consumes no round.

```json
{
  "phase": "blocked",
  "blocked": [{"obstacle": "missing-reviewer", "actor": "coordinator", "fix": "Assign a fresh independent reviewer."}],
  "review_round": 0,
  "ready": false,
  "next": {"action": "assign-reviewer"}
}
```

In a separate qpdf attempt, all requirements pass after approval of the current revision and successful cleanup.

```json
{
  "phase": "ready",
  "expected": 67,
  "tested": 67,
  "missing": [],
  "blocked": [],
  "review_round": 1,
  "ready": true,
  "next": null
}
```

The final report includes counts for `missing`, `implemented`, `tested`, `blocked` and `out-of-scope`, including zeros.
It lists exclusions with reasons, blocked rows, unresolved findings and outstanding human actions.
Completion alone never triggers delivery.

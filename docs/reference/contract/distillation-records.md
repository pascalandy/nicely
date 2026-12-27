# Distillation records

This file defines the source inventory, frozen selection, and mutable progress of an official provider.
These repository records do not change the public `ncly` protocol.
[Examples](distillation-examples.md) show full and restricted qpdf selections.

## Versions and files

Each file is TOML with integer `format_version = 1` and `contract_version = 1`.
The format version identifies the shape and the contract version its rules.
A prose correction changes neither version. An incompatible change requires an explicit migration.
Unknown versions, unknown keys, wrong types, and duplicate table identities are errors.
Identifiers match `[a-z][a-z0-9]*(-[a-z0-9]+)*` unless a field specifies another grammar.
Strings are nonempty after whitespace removal. Arrays contain only their declared type.
Identity arrays contain no duplicates. Ordered `flags` arrays preserve repeated arguments.
An optional field is absent when unused. Empty strings cannot replace absent fields.

| File | Owner | Required top-level fields |
|---|---|---|
| `inventory.toml` | Source facts | Versions, `tool`, `sources`, `jobs`, `coverage` |
| `selection.toml` | Human scope decision | Versions, `inventory_sha256`, `request`, `waves` |
| `progress.toml` | Current work | Versions, `skill`, `selection_sha256`, `jobs` |

SHA-256 fields contain 64 lowercase hexadecimal characters and hash the referenced file's exact bytes.
`skill` retains a full 40-character lowercase Git SHA as provenance, never as a contract version.
Record paths are relative to the provider directory. Files remain distinct throughout a resumption.
Historical records without versions retain their legacy format until explicitly migrated.

## Offline validation

Tests match Go program literals to manifest programs, required bins and inventories.
Blocked jobs name planned commands. Implemented and tested command jobs name executable commands.

Run `just distill verify --offline qpdf` for one provider or `just distill verify --offline --all` for the catalog.
The checker reads providers without installing or running them.
It prints one JSON object per provider. Invalid records give field diagnostics and a nonzero exit.
Once a provider has a manifest, register it in the tool graph and the `use-nicely` task catalog.
Each provider slug has one row with its tasks in `skills/use-nicely/references/<domain>.md`.
Link each page once from the skill body. Keep the general description stable when you add a provider.
Diagnostics name the file. Unknown providers fail.

For a versioned record, save the frozen selection's lowercase SHA-256 in `selection.sha256` beside `selection.toml`.
Copy this value from `records/selection.sha256` written by `just distill start`.
The pin freezes the selection snapshot at attempt start; it is a freeze, not a review approval, and never derives from a progress update.
Review any change to the pin or selection against the original scope decision.

A valid unfinished record passes validation. The report lists missing jobs and counts declared tests.
Legacy records have no independent selection, so their historical tests earn no credit.
An offline check alone never produces a ready verdict.

## Inventory

`tool` is a table with required string fields `requested`, `executable`, `public_name`, and `version`.
`requested` preserves the user's tool name. A parenthesized executable must match the resolved executable. `public_name` follows the [provider identity](provider-identity.md) grammar.
Resolution uses an explicit tool-graph identity, before writing files.
ImageMagick resolves to executable `magick` and public name `imagemagick`.
An ambiguous alias reports its candidates and writes nothing. `rg` and `ripgrep-all` identify distinct tools.

Each optional `programs` table names a second program that the tool or its provider calls. It has string `executable` and `version`.
A second program without a table is not on the `PATH` of a live proof.

Each `sources` table has string `id`, `kind`, `revision`, `sha256`, and `location`, plus string-array `items`.
`kind` is `help`, `manual`, `openapi`, `graphql`, or `docs`.
`location` identifies the saved source. `sha256` hashes its bytes. `revision` names the upstream version or revision.
The source is available offline. Its digest describes the source, never the current progress.
`items` lists the extracted identifiers of every source operation, excluded operation, exposed parameter flag, and tracked example in that source.
Unexposed low-level tuning flags stay out of `items` and are recorded as bounded scope in `intake.toml`.
Item IDs are unique across sources and remain present when a coverage link disappears.

Each `jobs` table has string `id`, string `class`, and string-array `depends_on`.
`class` is `command` or `internal`. Each dependency names another inventory job.
Dependencies are acyclic. Internal jobs have their own result and assertions.
An excluded job additionally has `reason`, and `quote` when the reason requires it.
The [progress record](../../../.agents/skills/distill-a-provider/progress.md#keys) defines exclusion reasons.
An exclusion remains in the inventory. Its reason and source links remain reportable.

Each `coverage` table has string `id`, `source_id`, `kind`, `source`, `target`, and `job`.
It also has string-array `flags`, including `[]` for an unflagged call.
`kind` is `operation`, `flag`, or `example`. `source_id` names a source table.
`source` names the source command path or operation, as the [progress record](../../../.agents/skills/distill-a-provider/progress.md#the-source-of-a-job) defines.
`id` names an item of the referenced source, independently of its flags.
Each item listed in a source has a coverage row.
Repeated example flags do not erase an example's identity.

`target` is `result`, `variant`, `parameter`, `internal`, or `exclusion`.
`job` names an inventory job. `variant` and `parameter` additionally require string `name` and `assertion`.
`assertion` identifies the distinct observable effect that must pass, including a parameter's effect.
When present, `assertion` is an identifier, not prose.
`internal` targets an internal job. `exclusion` targets an excluded job.
The qpdf `--accessibility` flag is an encryption parameter. Acceptance of its argument alone proves no effect.
Source items never create extra jobs merely because their flags differ.
Distinct jobs have unique pairs of `source` and ordered `flags` in progress.
Coverage rows can share that pair because separate source examples can describe the same job.

## Selection

`request` is the original `Jobs` text, preserved verbatim.
`inventory_sha256` identifies the inventory used for the decision.
Each `waves` table has positive integer `id`, string `chosen`, and string-array `selected`.
Wave IDs are unique. `chosen` quotes the human's decision for that wave.
The first wave's `chosen` equals `request`. `selected` is nonempty and contains inventory job IDs.
Each selected job appears in only one wave. All transitive internal dependencies are selected too.
Each internal dependency belongs to the same wave as its consumer, or an earlier wave.
Excluded jobs cannot be selected.
For `all`, the first selection contains every eligible inventory job, including internal jobs.
For a restricted request, unselected jobs stay in the inventory and remain outside every wave.
Mutable progress never supplies the expected set.

The original selection is frozen before implementation.
The caller retains its SHA-256 separately from mutable progress, in the initiating decision or committed baseline.
A self-reported hash in progress alone cannot establish approval.
Completion requires the selection bytes to match that independently retained digest.
Missing selections, empty selections, and unapproved replacements prevent completion.

A replacement has required string `previous_sha256` and `approval` in addition to the normal selection fields.
`previous_sha256` names the previous frozen selection. `approval` quotes the new explicit human scope decision.
The previous selection remains available. The caller verifies the approval before pinning the replacement digest.
A new status, cost estimate, source refresh, or agent decision never authorizes replacement.

## Progress and completion

`selection_sha256` identifies the frozen selection. Each `jobs` table follows the [progress keys](../../../.agents/skills/distill-a-provider/progress.md#keys).
Versioned progress omits `waves`: the selection owns wave decisions.
Its optional `wave` is a positive integer referencing the selection.
`missing` and `out-of-scope` rows may remain outside every wave.
An absent progress row does not remove an inventory job or a selected ID.
All five existing [statuses](../../../.agents/skills/distill-a-provider/progress.md#statuses) remain valid for readable incomplete records.

Fields retain their declared types even when optional.
Job IDs are unique. `source`, `class`, `status`, and other textual keys are strings.
`flags` is a string array. `wave` is an integer. Unknown job keys are errors.
The [gap table](../../../.agents/skills/distill-a-provider/gaps.md) owns accepted gap names, including `out-of-credit`.
An uncompensated gap requires `blocked`, `owner`, `wave`, and `last_failure`.
The `prompt` exception requires `out-of-scope` with reason `interactive`.
A tested interactive prompt is invalid.

For completion through wave N, expected IDs are the union of selections through N.
The verified count is their intersection with jobs whose current evidence is valid.
A selected internal job counts exactly once, like a command job.
Missing rows, wrong waves, untested jobs, and invalid evidence prevent completion.
Additional tested rows cannot compensate for missing selected jobs.
Diagnostics identify the file, field, and job when available.
They report duplicate identities, missing work, additions, and exclusions separately.
Schema validity alone never establishes completion.

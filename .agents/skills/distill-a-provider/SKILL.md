---
name: distill-a-provider
description: Use to create, resume, extend, or refresh an official Nicely provider in this repository.
---

# Distill an official provider

Use this skill in a Nicely worktree to turn a CLI or HTTP API into an official provider under `providers/<tool>/`.
For a standalone provider repository outside Nicely, use `ncly skill view nicely-providers`.
Read `ncly skill view nicely` before running `ncly` commands. Resolve every path below from the worktree root.

A job is one observable result of a command, an HTTP method and path, a flag-selected operation, or a GraphQL field.
A wave groups the jobs requested by the human. The default scope is `Jobs: all`.
Work in a separate worktree on a fresh branch from `origin/main` for a new attempt.

## Request and permissions

- Take `Tool`, `Jobs` (default `all`), and optional `Consent` from the user. Clarify ambiguous tools or scope before writing
- Without `Consent`, deny all four grants: `dependencies`, `production_read`, `permanent_install`, and `publication`
- Dependencies allow only workspace installs without `sudo`. Other grants name exact destinations. Never infer one grant from another
- Support CLIs and HTTP APIs, including GraphQL. Stop and tell the user for other interfaces or rotating OAuth refresh tokens
- Work independently without copying open pull requests or prior runs. Reading merged providers on `main` (such as `providers/xz`) as a structural pattern is allowed. Resume only an explicitly named attempt
- Ask no question while a step can proceed. Record obstacles, owners, and fixes. Keep keys out of files, flags, and logs
- Keep notes, checklists, and working artifacts in the private attempt workspace, outside the checkout

## Distillation commands

`just distill` provides three technical verbs:

- `just distill start <tool> --workspace <dir> --input <folder> [--jobs all|<scope>] [--mode new|restart|extend|refresh] [--grants <file>]`
- `just distill status <tool> [--workspace <dir>]`
- `just distill verify <tool> --workspace <dir> [--run <filter>]` and `just distill verify --offline <tool|--all>`

Nicely never orchestrates models, review rounds, or pull requests. The user or harness decides when and how to run reviews.

## Steps

1. **Access, target, and identity.** Separate the requested name, public name, and executable (for example `ImageMagick`, `imagemagick`, `magick`).
   Check tools, access, and disposable targets with `.agents/skills/distill-a-provider/prerequisites.md`.
   Apply `docs/reference/contract/distillation-attempts.md` before any effect. Refuse `new` on an existing provider.
   For a restart, run `just distill start <tool> --mode restart --workspace <dir>` without new input or grants. Then run `just distill status <tool> --workspace <dir>`.
   Done when the identity, disposable target, and explicit grants are clear.

2. **Machine contract and intake.** Inspect CLI help, manuals, structured outputs, and exits, or API schemas and docs.
   Use only free, side-effect-free experiments. Check `.agents/skills/distill-a-provider/gaps.md`.
   Stage `intake.toml` and saved sources in a separate input folder outside `providers/`. Follow `docs/reference/contract/build-records.md`.
   Record inherited option variables under `[[env_vars]]` and removed safeguards under `[[disabled_protections]]`.
   Done when every sourced fact cites a saved source and revision, and gaps or unknowns are recorded.

3. **Scope and attempt start.** Follow `docs/reference/contract/distillation-records.md` and inspect `providers/gzip/intake.toml`, `providers/gzip/inventory.toml`, `providers/gzip/selection.toml`, and `providers/gzip/progress.toml` as a compact working example.
   Save upstream help/manual snapshots under `sources/` inside the input folder (matching `location = "sources/..."`).
   List every user-facing operation, excluded upkeep operation, and exposed parameter flag in `[[sources]].items`. Leave unexposed tuning flags out of `items` and record that bounded scope in `intake.toml`.
   Keep `[[sources]].items` unique lowercase kebab-case slugs. Never collapse case-sensitive flags like `-d`/`-D` or `-h`/`-H` to the same slug. Cover every listed item with one `[[coverage]]` row.
   Assign each job-selecting operation flag (for example `-d`, `-t`, `-l`) to one owning job (`kind = "operation"`, `target = "result"`).
   Add `kind = "flag"`, `target = "parameter"` rows only for flags the provider exposes and proves in `live.json` (each `parameter` row requires a matching `assertion` ID in `live.json`). Never duplicate another job's operation flags.
   Preserve `Jobs` verbatim (default `all`). Include transitive internal dependencies. Select every eligible job for `all`.
   Stage `inventory.toml` and `selection.toml` in the input folder.
   Run `just distill start <tool> --workspace <dir> --input <folder>` (add `--jobs "<scope>"` when narrower than `all`, or `--grants <file>` for explicit permissions).
   Use explicit `--mode extend` or `--mode refresh` for an existing provider. For upstream updates, follow `.agents/skills/distill-a-provider/refresh.md`.
   Copy `intake.toml`, saved sources, `inventory.toml`, `selection.toml`, and the generated `selection.sha256` into `providers/<tool>/`.
   Create `providers/<tool>/progress.toml` and workspace `records/progress.toml` per `.agents/skills/distill-a-provider/progress.md`.
   Validate `intake.toml` and the copied records in `providers/<tool>/` with `just distill verify --offline <tool>`.
   Done when `just distill status <tool> --workspace <dir>` matches the request, selection, and grants.

4. **Typed client and error map.** Follow `.agents/skills/distill-a-provider/rules.md`.
   Route every upstream call through `providers/<tool>/client/`. Use `sdk/wrap` (`Check`, `Exec`, `StreamFile`) inside `client/`, `sdk/provider` (`ConfirmOverwrite`, `PendingWrite`, `Display`, `PrintLine`, `Fail`) in handlers, and `sdk/platform` (`CheckRegularInput`, `CheckDistinctPaths`, `FileArg`, `FileOutput`).
   Cite saved sources for stderr patterns, map unmatched failures to `RUNTIME`, give invalid inputs and occupied outputs distinct codes, and reject malformed responses.
   Done when each mapping cites evidence and a safe read or documented free probe succeeds.

5. **Manifest, commands, and offline tests.** Build in `providers/<tool>/` with `domain = "<tool>"` and no `name`.
   Prefix own codes with `<TOOL>_`. Declare effects, typed `minimum`/`maximum` bounds, complete result and dry-run schemas, programs, and required keys.
   Follow `.agents/skills/distill-a-provider/effects.md` for writes, billing, and async jobs. Provide `--dry-run` with `pending_checks` for writes and billing.
   Put localized messages in `locales/en.toml`, teach when to use commands in `skill/SKILL.md`, and print localized stdout without `--json`.
   Verify prerequisites in both modes (`PREREQ_MISSING`, exit 78 when absent).
   Run offline Go tests (`provider.Check`, `providertest.Refuses`, `providertest.Cancels`) with and without required programs on `PATH`.
   Check `ncly describe <tool> <command> --json`, `ncly doctor <tool> --json`, and `ncly skill view <tool>` in the isolated workspace.
   Done when offline tests pass in both environments and implemented jobs are recorded in `progress.toml`.

6. **Registrations and real-tool verification.** Update `docs/tool-graph/graph.toml` (`status = "distilled"`, `provider = "<tool>"`).
   Update the theme page in `docs/reference/providers/`. Link a new theme page from `docs/reference/providers.md`.
   In `skills/use-nicely/references/<theme>.md`, add or update one row per provider slug. Describe the selected jobs in the user's words.
   For a new theme only, link the page from the body of `skills/use-nicely/SKILL.md`. Keep the description unchanged.
   Run `just check` offline and `just distill verify --offline <tool>`. Fix any failure before real-tool checks.
   Commit `providers/<tool>/live.json` with assertions for every selected job, refusal, and dry run, per `docs/reference/contract/distillation-live.md`.
   Use `Equal` for structured read outputs and `SHA256` for written file bytes.
   Run `just distill verify <tool> --workspace <dir>`. Mark verified jobs `tested` with `tool_version` and stable `evidence` (`live.json#<job>`) in both progress files, commit, and rerun until `ready: true`.
   Done when `just distill verify <tool> --workspace <dir>` returns `ready: true` and `target/` is empty. Confirm `just distill status <tool> --workspace <dir>` reports `phase: "ready"`.

7. **Report and optional review.** If the user asks for an independent review, the reviewer follows `.agents/skills/distill-a-provider/review.md` on the verified commit.
   Only after `ready: true`, execute explicitly granted delivery actions (`permanent_install`, `publication`) once at their exact destinations.
   Report counts for `missing`, `implemented`, `tested`, `blocked`, and `out-of-scope` (including zeros), verified job count, exclusions with reasons, blockers, and required human actions.
   If no action remains, end with `No action is left for you`.

---
name: nicely-provider
description: Use to distill a CLI or an HTTP API into an ncly provider, to extend a provider, or to review one.
---

# Nicely providers

Use these steps for official providers in a Nicely worktree. For the standalone Copier template, use `ncly skill view nicely-providers`.
Read `ncly skill view nicely` before running commands. Resolve each path from the worktree root.
A job is one observable result of a command, a method and path, a flag-selected job, or a GraphQL field.
A wave groups jobs chosen by the human. A provider is done when the wave that the human chose is verified and the final verdict passes.

## Request

- Take `Tool`, `Jobs` and optional `Consent` from the human through either entry in `docs/official-provider.md`. Clarify ambiguous tools or scope before writing
- Without `Consent`, deny all four grants. Record only explicit grants in `dependencies`, `production_read`, `permanent_install` and `publication`. Dependencies allow only workspace installs without sudo. Other grants name exact destinations. Never infer one from another
- Use only CLIs and HTTP APIs, including GraphQL. For other interfaces or for OAuth with a refresh token that rotates, stop and tell the human
- Continue independently without reading or reusing other pull requests or prior runs. Resume only the explicitly named attempt
- Ask no question while a step can continue. Record each obstacle, owner and fix. Keep keys out of files, flags and logs
- Read only the inputs for the current step. Record each check, command and result before ticking its step

## Steps

1. **Access, a test target, and the tools.** Resolve the public name and executable separately. For ImageMagick (magick), use `ImageMagick` as requested name, `imagemagick` as public name and `magick` as executable. Check access, programs and QA data with `providers/skill/nicely-provider/prerequisites.md`. Apply `docs/north-star/contract/distillation-attempts.md` before any effect. Refuse `new` on an existing provider or registration.
   For a restart, run `just distill init <tool> --mode restart --attempt <id> --workspace <dir>`. Omit new grants and input. Keep the selection, target, evidence and review count. Follow `just distill status <tool> --workspace <dir>` to the next unfinished check.
   Done when the identity, disposable target and permissions are clear. List missing programs, fixtures and human actions separately.
2. **The machine contract.** Inspect CLI help, manuals, structured output and exits, or API schemas and documentation. Use only free experiments without side effects. Check `providers/skill/nicely-provider/gaps.md`. Stage `intake.toml` and saved sources in a separate input folder outside `providers/`. Follow `docs/north-star/contract/build-records.md`.
   Done when each sourced fact cites a saved source and revision. Record gaps and unknowns.
3. **The selection.** Follow `docs/north-star/contract/distillation-records.md`. Map each operation, flag and example to inventory jobs. One row for `POST /graphql`, or for an executable that its flags drive, is never enough. Preserve `Jobs` verbatim. Include internal dependencies. Select every eligible job only for `all`. Never narrow scope for cost.
   Stage the versioned inventory and proposed selection in that folder. A missing digest never blocks this preparation. Never approve your own selection.
   For a clear new request without a pin, follow `docs/north-star/contract/distillation-request.md`.
   Hand off the proposal for independent matching. The coordinator runs initialization and returns the saved attempt. Stop with the dossier on disagreement.
   For a previously approved selection, use the independently retained digest.
   Run `just distill init <tool> --mode new --attempt <id> --workspace <dir> --input <folder> --selection-sha256 <pin>` only on that path.
   Use absolute paths and a fresh workspace ending in the ID. Add `--grants <file>` only for explicit permissions. For an existing provider, use explicit `extend` or `refresh` with separate paths. To refresh a provider for a new version of its tool, follow `providers/skill/nicely-provider/refresh.md`.
   Done when `just distill status <tool> --workspace <dir>` matches the request, selection and grants. See `docs/north-star/contract/distillation-status.md`. Resolve prerequisites inside the attempt. Only after successful initialization, copy intake, saved sources, versioned records and the approved pin to the candidate. Use the saved digest for progress. The candidate progress record, `providers/<tool>/progress.toml`, has one row per job. `providers/skill/nicely-provider/progress.md` defines its keys.
   Update working progress in `records/progress.toml` under the workspace.
4. **The client and the error map.** `providers/skill/nicely-provider/rules.md` holds the rules of the code and errors. Route every tool call through one typed client. Cite saved sources for stderr patterns. Map unmatched failures to `RUNTIME`. Give invalid inputs and occupied outputs distinct codes. Reject malformed responses. For files, validate documented fields, lengths and boundaries against file size in dry runs and execution.
   Done when each mapping cites evidence and a safe read succeeds. For write-only tools, use a free probe without effects. If none exists, document why. Reserve the first write for the verified disposable target.
5. **The manifest and commands.** Build in `providers/<tool>/`. Its manifest sets `domain = "<tool>"` and no `name`. Prefix own codes with `<TOOL>_`. Declare effects, result schemas, programs and required keys. Read `providers/skill/nicely-provider/effects.md` before writes, billing or asynchronous jobs. Provide dry runs for writes and billing. List deferred checks in JSON `pending_checks`. Put messages in `locales/en.toml`. Teach when to use each command in the provider skill.
   Print localized text on stdout in both modes without JSON. Check required programs before either mode. Return `PREREQ_MISSING` with exit 78 when absent. Stage new files privately beside the destination. Respect the umask and publish without replacement.
   Run offline Go tests including `provider.Check` with and without the wrapped program. Assert each own code and exit without skips. Use `providertest.Refuses` for identical Go handler refusals in both modes.
   Done when the isolated build follows the code rules with private HOME and XDG paths. Verify executable and sidecar fingerprints before each call. Check `ncly describe <tool> --json`, `ncly doctor <tool> --json` and `ncly skill view <tool>` there. Mark implemented jobs and name each internal consumer.
6. **Live tests and registration.** Prepare `docs/tool-graph/graph.toml` and `skills/use-nicely/SKILL.md` in the candidate before review. Mark the graph entry `distilled` with the provider name. Name the public tool and its jobs in the skill description. Review job wording manually. For qpdf, `finish` also looks for inspect, check or count before PDF in that description. Run `just check` offline. Resolve failures before review.
   Verify granted keys through `ncly`. Check each test's calls and cleanup against its grants. Block prefix sweeps and unapproved effects. Use a fresh empty owned target for local tests.
   Map frozen job IDs to exact Go test names and confirm each effect against the grants. Replace `<approved-ids>` with those names separated by `|`. Run `NCLY_TEST_TARGET=<target> NCLY_DISTILL_LIVE=1 go test ./providers/<tool>/... -run '^(<approved-ids>)$' -count=1 -v` in isolation. Assert each result, exact refusal and exit, effects and repeat safety. Check paging on page two. Block uncompensated gaps immediately. Block persistent tool failures after three fix rounds.
   Follow `docs/north-star/contract/distillation-live.md`. Commit `providers/<tool>/live.json` with one assertion per approved assertion ID. Add one for each refusal and dry run of a selected job. Pin the clean revision. Run `just distill check <tool>` on its records. Put the run settings in `live.json` of the workspace.
   Offline checks and raw tests earn no receipts. Follow `docs/north-star/contract/distillation-verdict.md`. Run `NCLY_DISTILL_LIVE=1 just distill live <tool> --workspace <dir>`. Leave the `Filter` field of `live.json` empty. Omit `--run` to exercise every approved case. Filters never confer permission. Report unsupported evidence as a blocker. Never credit skipped or unmatched tests.
   Once all live assertions for a job pass, mark it `tested`. Record `tool_version` and `evidence` in both progress files. After edits, commit, pin again, rerun checks and refresh receipts.
   Done when every selected job has current passing assertions or a documented block. Verify cleanup of exact owned paths and an empty target.
7. **Independent review.** A fresh reviewer follows `providers/skill/nicely-provider/review.md` on the tested revision. Replay `just distill review <tool> --workspace <dir>`. Only the independent coordinator appends an event with `--event <file>`. Report a missing reviewer as a block.
   Done when the current revision has clean approval and passing execution checks. Any edit requires fresh review. Allow three rounds. Rounds four and five each require prior coordinator authorization with a reason. Never start a sixth.
8. **Definition of done.** Run `just distill finish <tool> --workspace <dir>`. Require exit 0 and `ready` for the complete frozen selection. Report any refusal and next action. Only after `ready`, perform each granted delivery once at its exact destination. Installation and publication require separate grants.
   Report counts for `missing`, `implemented`, `tested`, `blocked` and `out-of-scope`, including zeros. Give the count of verified jobs, or "0 verified jobs" when none is `tested`. List exclusions with reasons, blocks, open findings and exact human actions. If none remain, end with "No action is left for you".

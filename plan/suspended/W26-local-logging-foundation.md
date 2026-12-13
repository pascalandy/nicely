---
id: W26
project: NCLY
status: active
label: wave:W26
skill_version: "4.5.0"
executor: agent
---

# W26: local-logging-foundation

## Goal

Livrer la fondation locale de journalisation structurée (`logs/history.jsonl`), le point d'observation unique fail-closed, le nettoyeur RE2 pur Go, les commandes `ncly log recent|report|clear`, et la mise à jour de `verify-nicely` sans aucune dépendance Go externe.

## Exit criteria

- [ ] SC1 : Chaque invocation observée écrit une entrée JSONL valide dans `$XDG_STATE_HOME/nicely/logs/history.jsonl` avec rotation sur 2 fichiers de 1 Mo, zéro dépendance Go externe ajoutée à `go.mod`, et une sortie `--json` stdout et stderr identique à l'octet près.
- [ ] SC2 : `internal/cli/root.go` enregistre un `lead_error_code` non vide pour chaque échec cœur (ou `failed_check_codes` pour `doctor`), exactement 1 observation pour `ncly skill view nicely`, et 2 observations pour un `ncly agent run` dont le sous-agent appelle `ncly`.
- [ ] SC3 : Tout provider `custom` ou binaire fantôme sur `PATH` échoue en mode fermé (`custom`, `CUSTOM_ERROR`, `CUSTOM_WARNING`), `ncly log report --doctor` n'exporte que `{id, status, code}` pour `auth.grants` et les contrôles privés, le nettoyeur RE2 passe ses fixtures synthétiques, et `just gitleaks` reste vert.
- [ ] SC4 : Les commandes `ncly log recent`, `ncly log report` et `ncly log clear` passent `spec_test.go`, `compat_test.go`, `just check`, et la vérification `verify-nicely` sur Linux (`om1`) et macOS (`mini`), avec le skill intégré `nicely` mis à jour.

## Epics

### E01: Establish observability config controls, dry-run contract, and test harness isolation → #585

- Traces: [BC §3.1](../00-business-case.md#31-contrôles-de-configuration-variables-denvironnement-et-isolation), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), SC1, FR-01, FR-02, NFR-01, NFR-04
- Executor: agent
- Problem (CMO): Nicely has no configuration keys, environment switch rules, or test-harness isolation for local logging and outbound telemetry. Without these foundations, local logs break dry-run and directory-fingerprint scenarios.
- Outcome (FMO): Core contracts define the observability rules. `sdk/config` and `sdk/command` enforce the `log` and `telemetry` switches under `D066`. Every owned run, scenario harness, and release script isolates observability directories and disables outbound telemetry.

#### E01-T01: Expand core contract documents for local logging and observability boundaries → #593

- Kind: chore · Executor: agent · State: todo
- Today: `docs/north-star/contract/observability.md` defines only the channel overview and collapse placeholders from `D085`. The five sibling contract files omit observability state exemptions, `NCLY_NO_LOG`, `NCLY_NO_TELEMETRY`, `DO_NOT_TRACK`, `NCLY_INTERNAL_DESCRIBE`, and official provider provenance rules.
- After: All six contract documents specify the approved W26 observability contract clearly within `just limits` word and size limits, so downstream implementers never need to open `00-business-case.md`.
- Traces: [BC §3.1](../00-business-case.md#31-contrôles-de-configuration-variables-denvironnement-et-isolation), [BC §3.2](../00-business-case.md#32-point-dobservation-unique-exclusions-et-listes-blanches-officielles), [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), FR-01, FR-02
- Contract:
  - `history.jsonl` schema v1 fields: `schema_version` (`1`), `ts` (UTC RFC 3339), `invocation_id` (UUIDv7), `ncly_version`, `contract_version`, `os` (`macOS`/`Linux`/`other`), `arch`, `lang` (matched catalog tag, `en-XA` mapped to `other`), `target_kind` (`core`/`bundled`/`official`/`custom`/`unknown`), `provider_slug` (real on disk, collapsed on export), `command_path`, `flag_names`, mode booleans (`json`, `no_input`, `dry_run`, `force`, `has_run_id`, `stdin_tty`, `stdout_tty`, `verbose`), `exit_code`, `ok`, `lead_error_code`, `error_codes`, `warning_codes`, `protocol_rule` (JSON mode only), `item_count`, `item_error_count`, `item_error_codes`, `run_id` (local only, omitted on report export), `duration_ms`.
  - Local storage and lock bounds: `$XDG_STATE_HOME/nicely/logs/history.jsonl` (`0600`), 2-file `1 MB` rotation to `history.1.jsonl`, persistent `logs/history.lock`, `100 ms` passive lock wait (silent drop, no `F_FULLFSYNC`), `500 ms` `log clear` lock wait (`TEMPORARY` exit 75), empty `State` (`sdk/config/config.go:50`) no-op.
  - Precedence and switches: `NCLY_NO_LOG` and `NCLY_NO_TELEMETRY` obey `D066` (`1` disables, `""`/`0` off, other fails closed OFF with exit 2 `USAGE_INVALID`; `--help`, `--version`, completion allowed). `log` precedence: `NCLY_NO_LOG` > invalid config > `config.local.toml` > `config.toml` > `true` (unaffected by `DO_NOT_TRACK`). `telemetry` precedence: lenient `DO_NOT_TRACK` (`1`/`true`/`yes`/`on`/`y`) > `NCLY_NO_TELEMETRY` > invalid config > CI/dev-build > `config.local.toml` > `config.toml` > `notice-pending` > `true`.
  - Provenance and scrubbing: `official` requires official slug, `$XDG_DATA_HOME/nicely/extensions/` path (never arbitrary `PATH` or `$XDG_CONFIG_HOME/nicely/providers/`), and zero non-allowlisted manifest entries; non-official entries collapse to `custom`, `CUSTOM_ERROR`, `CUSTOM_WARNING` and omit `command_path`, `flag_names`, `run_id`. Pure-Go RE2 scrubber covers token prefixes, `Authorization` headers, JWTs, credential URLs, emails, rune-boundary `$HOME`/user/host/custom slugs/`*_API_KEY` env values (never OS keychain), token-level path redaction keeping trailing error text, high-entropy runs (`>= 32` chars, Shannon `>= 3.5`), and structured `{id, status, code}` export for `auth.grants` and custom doctor checks.
- Acceptance:
  - [ ] `docs/north-star/contract/observability.md` documents every `history.jsonl` schema v1 field, rotation and lock bounds, provenance and `custom` collapse rules, and RE2 plus structured `--doctor` scrubbing rules listed in `Contract`.
  - [ ] `docs/north-star/contract/global-flags.md` documents flagless `NCLY_NO_LOG` and `NCLY_NO_TELEMETRY` under `D066`, lenient `DO_NOT_TRACK`, and the `--dry-run` observability exemption.
  - [ ] `docs/north-star/contract/configuration.md` documents top-level boolean keys `log` and `telemetry` and both precedence chains from `Contract`.
  - [ ] `owned-runs.md`, `programs-that-ncly-runs.md`, and `providers.md` document `NCLY_NO_TELEMETRY=1`, `NCLY_TEST_TELEMETRY_ENDPOINT`, `NCLY_INTERNAL_DESCRIBE`, and `$XDG_DATA_HOME/nicely/extensions/` provenance.
  - [ ] `uv run --no-project --python 3.12 just test-docs` and `just limits --base origin/main` exit 0.
- Verify: `just check`
- Out of scope: `core-spec.md`, `architecture.md`, and `docs/telemetry.md` (covered in E04-T05, E04-T01, and W27)
- Traps: Want: Short sentences under 25 words with no em dashes or curly quotes, keeping every edited file under 10,000 bytes. Not: Long paragraphs that fail `just limits`.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E01-T01",
  "blocked_by": [],
  "needs": [],
  "touches": [
    "docs/north-star/contract/observability.md",
    "docs/north-star/contract/global-flags.md",
    "docs/north-star/contract/configuration.md",
    "docs/north-star/contract/owned-runs.md",
    "docs/north-star/contract/programs-that-ncly-runs.md",
    "docs/north-star/contract/providers.md"
  ]
}
```

#### E01-T02: Add observability config booleans and D066 flagless switch refusal → #594

- Kind: feature · Executor: agent · State: todo
- Today: `sdk/config.Config` (`sdk/config/config.go:66`) declares only `Lang`. `command.Refused` (`sdk/command/line.go:202`) checks only variables listed in `contract.GlobalFlags`, so invalid `NCLY_NO_LOG` or `NCLY_NO_TELEMETRY` values are ignored.
- After: `sdk/config.Config` parses `Log *bool` (`toml:"log"`) and `Telemetry *bool` (`toml:"telemetry"`), keeping empty `State` (`sdk/config/config.go:50`) as an explicit no-op. `command.Refused` enforces `D066` on `NCLY_NO_LOG` and `NCLY_NO_TELEMETRY` without adding CLI flags to `contract.GlobalFlags`.
- Traces: [BC §3.1](../00-business-case.md#31-contrôles-de-configuration-variables-denvironnement-et-isolation), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), FR-01, NFR-01
- Contract: `Config.Log *bool`, `Config.Telemetry *bool`, and `command.Refused` returning `USAGE_INVALID` (exit 2) for values other than `""`, `"0"`, or `"1"`
- Acceptance:
  - [ ] `go test ./sdk/config/...` passes. It proves `Log` and `Telemetry` default to `true`, `config.local.toml` overrides `config.toml`, invalid config fails closed OFF, and empty `State` returns no write path.
  - [ ] `go test ./sdk/command/...` passes. It proves `NCLY_NO_LOG=true` and `NCLY_NO_TELEMETRY=yes` fail with `USAGE_INVALID` while `""`, `"0"`, `"1"`, `--help`, `--version`, and completion succeed.
  - [ ] `go test ./internal/cli -run TestGlobalFlagsAgreeWithTheSpec` passes, confirming `contract.GlobalFlags` gains no CLI flag.
  - [ ] `git diff go.mod` stays empty, proving zero external Go dependencies were added.
- Verify: `just check`
- Out of scope: `DO_NOT_TRACK` evaluation for outbound telemetry and `notice-pending` state (W27)
- Traps: Want: Split path helpers from `sdk/config/config.go` (already over 10,000 bytes) into `sdk/config/paths.go` in a non-behavioral commit first so `just limits` passes, and keep `NCLY_DEBUG` unchanged. Not: Growing `sdk/config/config.go` past its existing size or turning every unknown `NCLY_` variable into a refusal.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E01-T02",
  "blocked_by": [
    {"id": "E01-T01", "why": "contract: it defines config keys and D066 flagless switch rules"}
  ],
  "needs": [],
  "touches": [
    "sdk/config/config.go",
    "sdk/config/paths.go",
    "sdk/config/config_test.go",
    "sdk/command/line.go",
    "sdk/command/line_test.go"
  ]
}
```

#### E01-T03: Isolate observability state across owned runs and Go test harnesses → #595

- Kind: chore · Executor: agent · State: todo
- Today: `owned_run.go` does not strip `NCLY_TEST_TELEMETRY_ENDPOINT` or mask `NCLY_NO_TELEMETRY=1`. `sdk/providertest/predicts.go` and `cmd/ncly/scriptcmds_test.go` (already over 10,000 bytes) flag writes under `$XDG_STATE_HOME/nicely/logs/` as unexpected side effects. `setupHome` does not set `NCLY_NO_TELEMETRY=1`.
- After: Every owned run masks `NCLY_NO_TELEMETRY=1`, strips `NCLY_TEST_TELEMETRY_ENDPOINT`, and preserves caller `NCLY_NO_LOG` and `NCLY_NO_TELEMETRY`. `fingerprint()` moves to `cmd/ncly/scriptcmds_snapshot_test.go` (keeping `scriptcmds_test.go` within `just limits`), both test snapshot harnesses ignore resolved `logs/` and `telemetry/` directories and newly created state ancestors, and `setupHome` sets `NCLY_NO_TELEMETRY=1`.
- Traces: [BC §3.1](../00-business-case.md#31-contrôles-de-configuration-variables-denvironnement-et-isolation), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), FR-02, NFR-04
- Contract: `sdk/providerrepo/owned_run.go:50-56,120`, `sdk/providertest/predicts.go:36,154-181`, `cmd/ncly/scriptcmds_test.go:149-181`, `cmd/ncly/scriptcmds_snapshot_test.go`, `cmd/ncly/script_test.go:253-261`
- Acceptance:
  - [ ] `go test ./sdk/providerrepo/... ./sdk/providertest/...` passes. `TestAScratchRunKeepsNothingElse` proves `NCLY_NO_TELEMETRY=1` is masked and `NCLY_TEST_TELEMETRY_ENDPOINT` is stripped.
  - [ ] `go test ./sdk/providertest -run TestPredicts` passes. Resolved `logs/` and `telemetry/` writes and new `$XDG_STATE_HOME/nicely` ancestors pass while illegal user-file or run-record writes fail.
  - [ ] `go test ./cmd/ncly -run TestScript` passes, proving `setupHome` sets `NCLY_NO_TELEMETRY=1` and extracted `fingerprint()` skips resolved `logs/` and `telemetry/`.
  - [ ] `just limits --base origin/main` exits 0 without growing `cmd/ncly/scriptcmds_test.go`.
- Verify: `just check`
- Out of scope: Shell verification and release scripts (E01-T04) and registering `ncly-telemetry-flush` in `cmd/ncly/script_test.go` (W27)
- Traps: Want: Extract `fingerprint()` into `cmd/ncly/scriptcmds_snapshot_test.go` in a first non-behavioral commit and resolve state directories via `config.Locate` or `ts.Getenv("XDG_STATE_HOME")`. Not: Growing `scriptcmds_test.go` above its current size or matching literal `$XDG_STATE_HOME` strings.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E01-T03",
  "blocked_by": [
    {"id": "E01-T01", "why": "contract: it defines owned-run and dry-run observability isolation"}
  ],
  "needs": [],
  "touches": [
    "sdk/providerrepo/owned_run.go",
    "sdk/providertest/isolation_test.go",
    "sdk/providertest/predicts.go",
    "cmd/ncly/scriptcmds_test.go",
    "cmd/ncly/scriptcmds_snapshot_test.go",
    "cmd/ncly/script_test.go"
  ]
}
```

#### E01-T04: Disable outbound telemetry in verification and release shell scripts → #615

- Kind: chore · Executor: agent · State: todo
- Today: `.agents/skills/verify-nicely/scripts/verify.sh`, `scripts/release-check.sh`, and `VERIFY_ENV` in `scripts/release-verify.sh:84` do not export `NCLY_NO_TELEMETRY=1`.
- After: All three scripts export `NCLY_NO_TELEMETRY=1` so local verification and release checks never queue or send outbound telemetry.
- Traces: [BC §3.1](../00-business-case.md#31-contrôles-de-configuration-variables-denvironnement-et-isolation), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), FR-02, NFR-04
- Contract: `NCLY_NO_TELEMETRY=1` exported in `.agents/skills/verify-nicely/scripts/verify.sh`, `scripts/release-check.sh`, and `scripts/release-verify.sh:84`
- Acceptance:
  - [ ] `bash scripts/release-check-test.sh` and `bash scripts/release-verify-test.sh` exit 0, confirming `release-check.sh` and `VERIFY_ENV` set `NCLY_NO_TELEMETRY=1`.
  - [ ] `.agents/skills/verify-nicely/scripts/verify.sh` exports `NCLY_NO_TELEMETRY=1` inside the generated scratch wrapper, and `just release-lint` exits 0.
- Verify: `just check`
- Out of scope: Go owned-run and test-harness isolation (E01-T03)
- Traps: Want: Preserve POSIX and Bash 3.2 compatibility tested by `just release-lint`. Not: Adding Bash 4 syntax to macOS scripts.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E01-T04",
  "blocked_by": [
    {"id": "E01-T01", "why": "contract: it defines telemetry suppression across owned and release scripts"}
  ],
  "needs": [],
  "touches": [
    ".agents/skills/verify-nicely/scripts/verify.sh",
    "scripts/release-check.sh",
    "scripts/release-verify.sh"
  ]
}
```

#### E01-QA1: QA: Establish observability config controls, dry-run contract, and test harness isolation → #600

- Kind: qa · Executor: QA agent on the QA machine · State: todo · Verdict: —
- Procedure: Read $HOME/.claude/skills/rolling-wave-planning/references/qa-task.md and follow every applicable step
- Context: This epic establishes the W26 observability contracts, `sdk/config` and `D066` switch rules, and owned-run plus test-harness isolation. Verification confirms on macOS (`mini`) that config precedence, switch refusals, and dry-run isolation work together without regressions or external Go dependencies.
- Traces: [BC §3.1](../00-business-case.md#31-contrôles-de-configuration-variables-denvironnement-et-isolation), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), SC1, FR-01, FR-02, NFR-01, NFR-04
- QA scenarios (≤ 8):
  - [ ] FR-01, NFR-01: Run `go test ./sdk/config/... ./sdk/command/...` and `git diff origin/main -- go.mod` on `mini`. All config and `D066` tests pass, and `go.mod` shows zero new dependencies.
  - [ ] FR-01: Run `NCLY_NO_LOG=true ncly doctor --json` and `NCLY_NO_TELEMETRY=yes ncly doctor --json` via `just verify`. Both commands exit 2 with `USAGE_INVALID`, while `NCLY_NO_LOG=true ncly --help` exits 0.
  - [ ] FR-02: Run `NCLY_NO_LOG=1 NCLY_TEST_TELEMETRY_ENDPOINT=http://127.0.0.1:9999 uv run --no-project --python 3.12 just test` on `mini`. `TestAScratchRunKeepsNothingElse`, `predicts`, and all testscript scenarios pass with `NCLY_NO_TELEMETRY=1` masked in owned runs.
  - [ ] FR-01, FR-02, NFR-04: Run a cross-task check combining `E01-T01` through `E01-T04` via `just verify`. Set `log = false` and `telemetry = false`, run `ncly doctor --json` and `ncly auth login deepgram --dry-run --json`, and confirm identical JSON envelopes with zero unexpected writes.
- Also check: Every verified task Acceptance item passes on the default branch. `just check` passes.
- Traps: Want: Run each scenario once on `mini` with verbatim command transcripts. Not: Auditing unrelated providers outside E01.
- Output: QA report comment, verdict label, and one issue for each finding. Send the PM relay with exactly three summary lines (Scope, Verdict, and Next), scenario results, findings, and verdict. Because this epic delivers CLI and SDK rules without a graphical interface, state `no visual evidence: CLI-only nonvisual epic`.
- Record owner: Local worker or implementer on the coordinator machine. Record PR implementer: the implementer who runs required checks and opens the small record PR. Durable run root: `$HOME/projects/.qa-evidence/nicely/<run>/`. Evidence recipe: `just verify quote "$run" doctor`. Repository record path: `docs/qa/<run>.json`. The QA session makes no commit and no PR.
- Evidence handoff: Authorized transfer actor is the coordinator via `scp` from `mini`. Durable relay folder on the coordinator machine: `$HOME/projects/.qa-evidence/nicely/<run>/`, outside worktrees and caches. Recipient machine: `om1`. Confirm that the delivered transcripts and run record are readable there.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{"id": "E01-QA1", "verifies": ["E01-T01", "E01-T02", "E01-T03", "E01-T04"], "needs": []}
```

### E02: Capture every final command outcome with fail-closed official allowlists → #586

- Traces: [BC §3.2](../00-business-case.md#32-point-dobservation-unique-exclusions-et-listes-blanches-officielles), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC2, SC3, FR-03, FR-04, FR-05, NFR-01, NFR-02, NFR-04
- Executor: agent
- Problem (CMO): `internal/cli/root.go` discards structured outcomes after printing answers. `skill` omits manifest warning declarations. Core has no compiled per-slug allowlists or provenance checks to separate official providers from custom or shadowed binaries.
- Outcome (FMO): Core observes every final `contract.Outcome` once in `internal/cli/root.go`. Core preserves Codex sub-agent calls inside `ncly agent run` without double-counting `ncly skill`. Core classifies every provider fail-closed against compiled official allowlists.

#### E02-T01: Expose SDK observation accessors for outcomes, provider answers, and language tags → #596

- Kind: feature · Executor: agent · State: todo
- Today: `command.Finish` (`sdk/command/answer.go:106-118`) returns only an exit code and hides synthesized `WriteFailure`. `contract.ProviderAnswer` (`sdk/contract/answercheck.go:29-34`) exposes no parsed summary of error codes, warning codes, or batch item counts. `sdk/i18n.Printer` (`sdk/i18n/i18n.go:216-222`) exposes no accessor for the matched catalog tag.
- After: `command.FinishOutcome` returns both the exit code and the final `contract.Outcome`. `contract.ProviderAnswer` exposes a read-only summary accessor for error codes, warning codes, and batch item error summaries. `Printer.Tag()` returns the matched catalog tag, collapsing `en-XA` to `"other"`.
- Traces: [BC §3.2](../00-business-case.md#32-point-dobservation-unique-exclusions-et-listes-blanches-officielles), FR-03, NFR-01
- Contract: `command.FinishOutcome`, `contract.ProviderAnswer` summary accessor, and `i18n.Printer.Tag()`
- Acceptance:
  - [ ] `go test ./sdk/command/...` passes. `command.FinishOutcome` returns `WriteFailure` in the returned `contract.Outcome` when stdout fails and matches `command.Finish` byte for byte.
  - [ ] `go test ./sdk/contract/...` passes. The `ProviderAnswer` summary accessor returns `error_codes`, `warning_codes`, `item_count`, `item_error_count`, and `item_error_codes` for object, report, and batch envelopes.
  - [ ] `go test ./sdk/i18n/...` passes. `Printer.Tag()` returns the matched catalog tag for `en`, `fr-CA`, and unknown inputs, and maps `en-XA` to `"other"`.
  - [ ] `git diff go.mod` stays empty.
- Verify: `just check`
- Out of scope: Wiring these accessors into `internal/cli/root.go` (E02-T04)
- Traps: Want: Add `command.FinishOutcome` beside `command.Finish` and place the `ProviderAnswer` summary accessor in sibling `sdk/contract/answercheck_summary.go` so `answercheck.go` stays under 10,000 bytes. Not: Breaking the `command.Finish` signature or growing `answercheck.go` past `just limits`.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E02-T01",
  "blocked_by": [
    {"id": "E01-T01", "why": "contract: it defines observed outcome fields and resolved language tags"}
  ],
  "needs": [],
  "touches": [
    "sdk/command/answer.go",
    "sdk/command/answer_test.go",
    "sdk/contract/answercheck.go",
    "sdk/contract/answercheck_summary.go",
    "sdk/contract/answercheck_test.go",
    "sdk/i18n/i18n.go",
    "sdk/i18n/i18n_test.go"
  ]
}
```

#### E02-T02: Declare skill manifest warnings and compile per-slug official allowlists → #597

- Kind: feature · Executor: agent · State: todo
- Today: `providers/skill/manifest.toml:64` omits its five warning codes and check-ID enum. Core has no compiled per-slug official allowlist and no conservative provenance classifier that rejects `PATH` shadow binaries.
- After: `providers/skill/manifest.toml` declares all five `[[warnings]]` and the check-ID `enum`. `internal/cli/observe_allowlist.go` compiles per-slug allowlists from `providers/*/manifest.toml` plus synthesized core check IDs (`<slug>.<program>`, `<slug>.status`, `extensions.<slug>`, `auth.<official-service>`, `core.*`, `auth.keychain`, `auth.grants`). The classifier marks every provider fail-closed.
- Traces: [BC §3.2](../00-business-case.md#32-point-dobservation-unique-exclusions-et-listes-blanches-officielles), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), FR-05, NFR-02
- Contract: `providers/skill/manifest.toml` warnings and enum, plus `internal/cli/observe_allowlist.go` provenance and collapse rules
- Acceptance:
  - [ ] `providers/skill/manifest.toml` declares `SKILL_SHADOWED`, `SKILL_NO_SOURCE`, `SKILL_INVALID`, `SKILL_SOURCE_MISSING`, `SKILL_NAME_MISMATCH`, and `id = { enum = ["skill.sources", "skill.names", "skill.files"] }`, aligned with `providers/skill/spec.md`.
  - [ ] `go test ./internal/cli -run TestObserveAllowlist` passes. It cross-checks compiled allowlists against `providers/*/manifest.toml` and `providers/*/spec.md`, including `<slug>.<program>` (`doctor_programs.go:26`) and `<slug>.status` (`doctor_status.go:33`).
  - [ ] `go test ./internal/cli -run TestObserveProvenance` passes. An external binary classifies as `official` only in `$XDG_DATA_HOME/nicely/extensions/` with zero extra manifest entries. Any `PATH` shadow classifies as `custom`.
  - [ ] `go test ./internal/cli -run TestObserveCollapse` passes. Unrecognized tokens collapse to `CUSTOM_ERROR`, `CUSTOM_WARNING`, and `custom`, and `custom` targets omit `command_path`, `flag_names`, and `run_id`.
- Verify: `just check`
- Out of scope: Mirroring the allowlists in the Cloudflare Worker TypeScript code (W27)
- Traps: Want: Exact membership against `contract.Core` and compiled per-slug sets. Not: Prefix matching on code strings or trusting `PATH` executables.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E02-T02",
  "blocked_by": [
    {"id": "E01-T01", "why": "contract: it defines official provenance and fail-closed allowlist rules"}
  ],
  "needs": [],
  "touches": [
    "providers/skill/manifest.toml",
    "providers/skill/spec.md",
    "providers/skill/testdata/script/skill_status.txtar",
    "internal/cli/observe_allowlist.go",
    "internal/cli/observe_allowlist_test.go"
  ]
}
```

#### E02-T03: Narrow internal skill describe marker for nested observation → #598

- Kind: feature · Executor: agent · State: todo
- Today: `providers/skill/described.go:29` calls `"$NCLY_BIN" describe --json` without a dedicated marker. Observation cannot distinguish internal `skill` lookups from Codex sub-agent `ncly` calls inside `ncly agent run` (`providers/agent/prepare.go:125`).
- After: `providers/skill/described.go:29` sets `NCLY_INTERNAL_DESCRIBE=1` through `runner.Environ`. `internal/cli/dispatch.go:220` clears `"NCLY_INTERNAL_DESCRIBE": ""` before starting any downstream provider.
- Traces: [BC §3.2](../00-business-case.md#32-point-dobservation-unique-exclusions-et-listes-blanches-officielles), FR-04
- Contract: `NCLY_INTERNAL_DESCRIBE=1` set only by `providers/skill/described.go` and cleared by `internal/cli/dispatch.go`
- Acceptance:
  - [ ] `go test ./providers/skill/...` proves `providers/skill/described.go` passes `NCLY_INTERNAL_DESCRIBE=1` to its internal `describe --json` child call.
  - [ ] `go test ./internal/cli -run TestDispatchClearsInternalDescribe` proves `internal/cli/dispatch.go` clears `NCLY_INTERNAL_DESCRIBE` in provider child environments even when set in the parent process.
  - [ ] `providers/agent/prepare.go:125` remains unchanged and never sets `NCLY_INTERNAL_DESCRIBE`.
- Verify: `just check`
- Out of scope: Skipping flusher spawn on `NCLY_BIN` or `NCLY_VERSION` (W27)
- Traps: Want: One dedicated marker narrowed to `providers/skill/described.go`. Not: Skipping observation whenever `NCLY_BIN` is set, which hides `ncly agent run` sub-agent calls.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E02-T03",
  "blocked_by": [
    {"id": "E01-T01", "why": "contract: it defines NCLY_INTERNAL_DESCRIBE forwarding rules"}
  ],
  "needs": [],
  "touches": [
    "providers/skill/described.go",
    "providers/skill/skill_test.go",
    "internal/cli/dispatch.go"
  ]
}
```

#### E02-T04: Capture final invocation outcome across every exit branch in cli.Main → #601

- Kind: feature · Executor: agent · State: todo
- Today: `internal/cli/root.go` returns exit codes from `Main` without building a unified invocation record. Core failures, `auth status` `HumanNeeded`, `doctor` `HumanNeeded`, JSON provider answers, protocol failures, and human-mode provider calls are not observed.
- After: `internal/cli/root.go` observes every non-excluded invocation once on the final `contract.Outcome` via `internal/cli/observe.go`. Every `ok == false` core failure records a non-empty `lead_error_code`, except `doctor` `HumanNeeded` which records non-empty `failed_check_codes`.
- Traces: [BC §3.2](../00-business-case.md#32-point-dobservation-unique-exclusions-et-listes-blanches-officielles), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC2, FR-03, FR-04, NFR-04
- Contract: Single observation record builder in `internal/cli/observe.go` invoked from `internal/cli/root.go` `Main`
- Acceptance:
  - [ ] `go test ./internal/cli -run TestObserveCoreFailures` passes. `WriteFailure`, `form.PrintNext`, `Refused`, `UnknownCommand`, broken provider, and `auth status` `HumanNeeded` (closed core codes only, zero service names) record non-empty `lead_error_code`.
  - [ ] `go test ./internal/cli -run TestObserveDoctor` proves `doctor` `HumanNeeded` records allowlisted `failed_check_ids` and `failed_check_codes` while collapsing custom checks to `custom` and `CUSTOM_ERROR`.
  - [ ] `go test ./internal/cli -run TestObserveProviders` proves JSON providers record `ProviderAnswer` summaries and `protocol_rule`. Human-mode and `ResultText` providers record exact `exit_code` without `protocol_rule`.
  - [ ] `go test ./internal/cli -run TestObserveExclusions` proves `NCLY_INTERNAL_DESCRIBE=1`, `__complete`, `__completeNoDesc`, `--help`, bare `ncly` (`run == nil`), `--version`, `ncly log *`, `ncly telemetry *`, and `ncly-telemetry-flush` emit zero observations.
  - [ ] `go test -race ./internal/cli/...` passes with zero output drift on stdout or stderr.
- Verify: `just check`
- Out of scope: Writing observations to `logs/history.jsonl` on disk (E03-T03)
- Traps: Want: Observe once at the single return boundary of `cli.Main`, reading `statusReport` directly from `outcome.Data` without modifying `internal/cli/auth.go` (over 10,000 bytes). Not: Scattering logging calls inside individual command handlers or growing `auth.go`.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E02-T04",
  "blocked_by": [
    {"id": "E01-T02", "why": "code: observation reads resolved Log config and D066 refusal state"},
    {"id": "E02-T01", "why": "contract: it uses FinishOutcome, ProviderAnswer summary, and Printer.Tag"},
    {"id": "E02-T02", "why": "contract: it applies compiled allowlists and provenance classification"},
    {"id": "E02-T03", "why": "touches: both tasks edit internal/cli/dispatch.go and E02-T03 defines NCLY_INTERNAL_DESCRIBE"}
  ],
  "needs": [],
  "touches": [
    "internal/cli/root.go",
    "internal/cli/dispatch.go",
    "internal/cli/doctor.go",
    "internal/cli/observe.go",
    "internal/cli/observe_test.go"
  ]
}
```

#### E02-QA1: QA: Capture every final command outcome with fail-closed official allowlists → #603

- Kind: qa · Executor: QA agent on the QA machine · State: todo · Verdict: —
- Procedure: Read $HOME/.claude/skills/rolling-wave-planning/references/qa-task.md and follow every applicable step
- Context: This epic delivers SDK observation accessors, compiled per-slug official allowlists, conservative provenance checks, the `NCLY_INTERNAL_DESCRIBE=1` narrow marker, and the single `cli.Main` observation point. Verification confirms on `mini` that every core failure, provider call, and shadow binary classifies accurately with zero contract regression.
- Traces: [BC §3.2](../00-business-case.md#32-point-dobservation-unique-exclusions-et-listes-blanches-officielles), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC2, SC3, FR-03, FR-04, FR-05, NFR-01, NFR-02, NFR-04
- QA scenarios (≤ 8):
  - [ ] FR-03, NFR-01: Run `go test -race ./sdk/command/... ./sdk/contract/... ./sdk/i18n/... ./internal/cli/...` on `mini`. All observation, `FinishOutcome`, `auth status`, `doctor`, and `ProviderAnswer` tests pass, and `go.mod` adds zero dependencies.
  - [ ] FR-05, NFR-02: Run `just verify step "$run" doctor describe skill status --json` and `go test ./internal/cli -run 'TestObserveAllowlist|TestObserveProvenance|TestObserveCollapse'`. `skill` declares all 5 warnings and 3 check IDs. Any `PATH` shadow or custom provider collapses to `custom`, `CUSTOM_ERROR`, and `CUSTOM_WARNING`.
  - [ ] FR-04: Run `go test ./providers/skill/... ./internal/cli -run 'TestDispatchClearsInternalDescribe|TestObserveExclusions'`. `NCLY_INTERNAL_DESCRIBE=1` suppresses internal `skill` lookups, never leaks to providers, and preserves observation for `ncly agent run` sub-agent calls.
  - [ ] FR-03, FR-04, FR-05, NFR-04: Run a cross-task check combining `E02-T01` through `E02-T04`. Drive `ncly skill view nicely --json`, `ncly auth status --json`, `ncly doctor --json`, and an unknown command via `just verify`. Confirm byte-identical JSON envelopes and zero stderr noise.
- Also check: Every verified task Acceptance item passes on the default branch. `just check` passes.
- Traps: Want: Verify fail-closed behavior with both a custom provider and a `PATH` shadow binary. Not: Testing `logs/history.jsonl` persistence before E03 merges.
- Output: QA report comment, verdict label, and one issue for each finding. Send the PM relay with exactly three summary lines (Scope, Verdict, and Next), scenario results, findings, and verdict. Because this epic delivers internal CLI observation without a graphical interface, state `no visual evidence: CLI-only nonvisual epic`.
- Record owner: Local worker or implementer on the coordinator machine. Record PR implementer: the implementer who runs required checks and opens the small record PR. Durable run root: `$HOME/projects/.qa-evidence/nicely/<run>/`. Evidence recipe: `just verify quote "$run" doctor`. Repository record path: `docs/qa/<run>.json`. The QA session makes no commit and no PR.
- Evidence handoff: Authorized transfer actor is the coordinator via `scp` from `mini`. Durable relay folder on the coordinator machine: `$HOME/projects/.qa-evidence/nicely/<run>/`, outside worktrees and caches. Recipient machine: `om1`. Confirm that the delivered transcripts and run record are readable there.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{"id": "E02-QA1", "verifies": ["E02-T01", "E02-T02", "E02-T03", "E02-T04"], "needs": []}
```

### E03: Store rotated local history safely and scrub exported diagnostic reports → #587

- Traces: [BC §3.2](../00-business-case.md#32-point-dobservation-unique-exclusions-et-listes-blanches-officielles), [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC1, SC3, FR-04, FR-06, FR-07, NFR-01, NFR-02, NFR-03, NFR-04, NFR-05
- Executor: agent
- Problem (CMO): Observed invocation records are not written to disk. Concurrent calls lack a bounded locked JSONL store. Nicely has no pure-Go RE2 scrubber or structured `--doctor` filter to strip secrets and custom identifiers before export.
- Outcome (FMO): Core writes structured metadata to locked, 2-file size-rotated `logs/history.jsonl` with measured low latency. The pure-Go RE2 scrubber and structured `--doctor` filter remove secrets, private paths, and custom provider identifiers while keeping `just gitleaks` green.

#### E03-T01: Implement locked size-rotated local history store and schema compatibility tests → #599

- Kind: feature · Executor: agent · State: todo
- Today: `$XDG_STATE_HOME/nicely/logs/` has no Go storage layer and no stdlib UUIDv7 generator. It also lacks a bounded `logs/history.lock` writer with 2-file 1 MB rotation and a `history.jsonl` compatibility test in `sdk/contract/` (`compat_test.go` is already over 10,000 bytes).
- After: `internal/cli/log_store.go` writes, rotates, reads, and clears `logs/history.jsonl` and `logs/history.1.jsonl` (`0600`) under `logs/history.lock`. Passive append waits up to 100 ms, and clear waits up to 500 ms (`TEMPORARY` exit 75). Sibling `sdk/contract/compat_observability_test.go` protects the `history.jsonl` v1 schema.
- Traces: [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), FR-06, NFR-01, NFR-03, NFR-04, NFR-05
- Contract: `logs/history.jsonl` v1 JSONL record format (defined in `docs/north-star/contract/observability.md`), 1 MB 2-file rotation, 100 ms passive lock wait, and 500 ms `clear` lock wait
- Acceptance:
  - [ ] `go test -race ./internal/cli -run TestLogStore` passes. It proves UUIDv7 monotonicity, `0600` permissions, 1 MB rotation to `history.1.jsonl`, empty `State` no-op, and silent drop on passive timeout.
  - [ ] `go test ./internal/cli -run TestLogStoreClearContention` proves `Clear` waits up to 500 ms on `logs/history.lock`, returns a `TEMPORARY` error when held, and never deletes `logs/history.lock`.
  - [ ] `go test ./internal/cli -bench BenchmarkLogStoreAppend -benchtime=50x` reports p95 append overhead without `F_FULLFSYNC`.
  - [ ] `go test ./sdk/contract -run TestCompatObservability` passes with consumer compatibility cases for `history.jsonl` v1 records in `sdk/contract/compat_observability_test.go`.
  - [ ] `git diff go.mod` stays empty.
- Verify: `just check`
- Out of scope: Connecting `cli.Main` to `log_store.go` (E03-T03) and CLI commands `ncly log` (E04-T02)
- Traps: Want: Put compatibility tests in sibling `sdk/contract/compat_observability_test.go` and use plain write and close with persistent `history.lock`. Not: Growing `sdk/contract/compat_test.go` past `just limits`, calling `F_FULLFSYNC`, or unlinking `history.lock`.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E03-T01",
  "blocked_by": [
    {"id": "E01-T01", "why": "contract: it defines history.jsonl v1 schema and rotation bounds"}
  ],
  "needs": [],
  "touches": [
    "internal/cli/log_store.go",
    "internal/cli/log_store_test.go",
    "sdk/contract/compat_observability_test.go"
  ]
}
```

#### E03-T02: Implement pure-Go RE2 scrubber and structured doctor report filter → #602

- Kind: feature · Executor: agent · State: todo
- Today: Nicely has no pure-Go RE2 scrubber for exported diagnostic reports. It also has no structured filter that strips free text from `auth.grants` and custom provider doctor checks before rendering.
- After: `internal/cli/log_scrub.go` removes secrets, credentials, emails, private paths, high-entropy tokens, and exact sensitive environment values while preserving trailing error text. `internal/cli/log_doctor_filter.go` reduces `auth.grants` and custom or private doctor checks to `{id, status, code}` before rendering.
- Traces: [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC3, FR-07, NFR-01, NFR-02
- Contract: Pure-Go RE2 scrubber (`internal/cli/log_scrub.go`) and structured `--doctor` filter (`internal/cli/log_doctor_filter.go`)
- Risk note: Warning: Do not commit real credentials or real home paths into test fixtures. Build synthetic tokens in Go code so `just gitleaks` stays green.
- Acceptance:
  - [ ] `go test ./internal/cli -run TestScrubber` passes with Go stdlib `regexp.MustCompile` only. It covers token prefixes, `Authorization` headers, JWTs, credential URLs, emails, Unicode, overlapping spans, and high-entropy runs (`>= 32` chars, entropy `>= 3.5`).
  - [ ] `go test ./internal/cli -run TestScrubberExactValues` proves rune-boundary matching scrubs `$HOME`, username, hostname, custom slugs, and non-empty `*_API_KEY` env values without reading the OS keychain.
  - [ ] `go test ./internal/cli -run TestScrubberPathPreservesError` proves token-level path redaction keeps trailing error text intact.
  - [ ] `go test ./internal/cli -run TestFilterDoctorChecks` passes. `auth.grants` (including `GRANT_UNUSED`) and custom checks (`private-ledger` and `WORK_PRIVATE_AUTH`) export only `{id, status, code}` with `custom`, `CUSTOM_ERROR`, and `CUSTOM_WARNING`.
  - [ ] `just gitleaks` exits 0.
- Verify: `just check`
- Out of scope: Rendering `ncly log report` CLI output (E04-T02)
- Traps: Want: Programmatic synthetic fixtures and structured filtering before text rendering. Not: Regex-only scrubbing of `auth.grants` text or literal fake keys that trigger `.gitleaks.toml`.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E03-T02",
  "blocked_by": [
    {"id": "E02-T02", "why": "contract: doctor filter reuses compiled official check allowlists and provenance classifier"}
  ],
  "needs": [],
  "touches": [
    "internal/cli/log_scrub.go",
    "internal/cli/log_scrub_test.go",
    "internal/cli/log_doctor_filter.go",
    "internal/cli/log_doctor_filter_test.go"
  ]
}
```

#### E03-T03: Connect cli.Main observation to history store and prove end-to-end privacy and concurrency → #604

- Kind: feature · Executor: agent · State: todo
- Today: `internal/cli/observe.go` builds final-outcome records in memory without writing them to `logs/history.jsonl`. No end-to-end scenario verifies 50 parallel invocations, single `skill` observation, nested `agent run` sub-calls, or `DO_NOT_TRACK` independence.
- After: `internal/cli/observe.go` writes every non-excluded invocation to `logs/history.jsonl` when `log` is enabled. Passive filesystem errors and lock timeouts are ignored silently. Automated scenarios and a 50-process concurrency test prove privacy, nested observation, and zero contract drift.
- Traces: [BC §3.2](../00-business-case.md#32-point-dobservation-unique-exclusions-et-listes-blanches-officielles), [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC1, SC2, SC3, FR-04, FR-06, NFR-02, NFR-03, NFR-04
- Contract: Real `ncly` invocation persistence in `$XDG_STATE_HOME/nicely/logs/history.jsonl`
- Acceptance:
  - [ ] `go test ./cmd/ncly -run TestLogConcurrency50` launches 50 parallel `ncly` processes. Every line in `history.jsonl` parses as valid JSONL, and timed-out contenders drop silently without altering stdout, stderr, or exit code.
  - [ ] `just scenario log_observe` passes. `--json` output matches `NCLY_NO_LOG=1` byte for byte, `DO_NOT_TRACK=1` keeps local `log` active, and `ncly skill view nicely` writes 1 entry.
  - [ ] `just scenario agent/agent_log_observe` passes using the stub-`codex` pattern from `providers/agent/testdata/script/agent_depth.txtar`, proving `ncly agent run` sub-agent calls write 2 entries.
  - [ ] `just scenario log_privacy` passes. A custom provider and a `PATH` shadow (`ncly-qpdf`) classify as `custom` and never store API keys, keychain values, raw payloads, or flag values.
  - [ ] `go test ./cmd/ncly -run TestScript` keeps `auth_dry_run`, `transcript_dry_run`, `agent_dry_run`, `skill_view`, and `skill_list` green.
- Verify: `just check`
- Out of scope: User-facing `ncly log recent|report|clear` subcommands (E04)
- Traps: Want: Keep `provider_slug` real on local disk for user debugging while classifying `target_kind` accurately. Not: Breaking existing dry-run snapshot scenarios.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E03-T03",
  "blocked_by": [
    {"id": "E01-T03", "why": "code: scenarios need isolated harness setupHome and fingerprint skips"},
    {"id": "E02-T04", "why": "touches: both tasks edit internal/cli/observe.go and E02-T04 builds the final-outcome record"},
    {"id": "E03-T01", "why": "contract: it connects observation to log_store.go"}
  ],
  "needs": [],
  "touches": [
    "internal/cli/observe.go",
    "testdata/script/log_observe.txtar",
    "testdata/script/log_privacy.txtar",
    "providers/agent/testdata/script/agent_log_observe.txtar",
    "cmd/ncly/log_concurrency_test.go"
  ]
}
```

#### E03-QA1: QA: Store rotated local history safely and scrub exported diagnostic reports → #606

- Kind: qa · Executor: QA agent on the QA machine · State: todo · Verdict: —
- Procedure: Read $HOME/.claude/skills/rolling-wave-planning/references/qa-task.md and follow every applicable step
- Context: This epic connects real `ncly` invocations to the locked, size-rotated `logs/history.jsonl` store and implements the pure-Go RE2 scrubber and structured `--doctor` filter. Verification confirms on `mini` that concurrent runs, rotation, privacy boundaries, and `gitleaks` safety all hold end to end.
- Traces: [BC §3.2](../00-business-case.md#32-point-dobservation-unique-exclusions-et-listes-blanches-officielles), [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC1, SC3, FR-04, FR-06, FR-07, NFR-01, NFR-02, NFR-03, NFR-04, NFR-05
- QA scenarios (≤ 8):
  - [ ] FR-06, NFR-03, NFR-04: Run `go test -race ./cmd/ncly -run TestLogConcurrency50` and `go test ./internal/cli -bench BenchmarkLogStoreAppend -benchtime=50x` on `mini`. All `history.jsonl` lines parse cleanly, `history.lock` stays intact, and the report records measured p95 latency.
  - [ ] FR-04, FR-06, NFR-04: Run `just verify step "$run" log skill view nicely --json` and `DO_NOT_TRACK=1 just verify step "$run" log doctor --json`. Inspect `$run/scratch/home/.local/state/nicely/logs/history.jsonl`. Confirm 1 entry for `skill view nicely`, local logging under `DO_NOT_TRACK=1`, and byte-identical JSON output.
  - [ ] FR-07, NFR-01, NFR-02: Run `go test ./internal/cli -run 'TestScrubber|TestFilterDoctorChecks'` and `just gitleaks` on `mini`. Every RE2 fixture, path-redaction test, retired `auth.grants` filter test, and `gitleaks` scan passes with zero new Go dependencies.
  - [ ] FR-06, FR-07, NFR-02, NFR-05: Run a cross-task check combining `E03-T01`, `E03-T02`, and `E03-T03`. Execute `just scenario log_observe agent/agent_log_observe log_privacy` and `go test ./sdk/contract -run TestCompatObservability`. Confirm live observed records match the compatibility suite and leak zero secrets.
- Also check: Every verified task Acceptance item passes on the default branch. `just check` passes.
- Traps: Want: Record the actual macOS p95 append latency number measured on `mini`. Not: Estimating latency from code inspection.
- Output: QA report comment, verdict label, and one issue for each finding. Send the PM relay with exactly three summary lines (Scope, Verdict, and Next), scenario results, findings, and verdict. Because this epic delivers local log storage and scrubbing without a graphical interface, state `no visual evidence: CLI-only nonvisual epic`.
- Record owner: Local worker or implementer on the coordinator machine. Record PR implementer: the implementer who runs required checks and opens the small record PR. Durable run root: `$HOME/projects/.qa-evidence/nicely/<run>/`. Evidence recipe: `just verify quote "$run" log`. Repository record path: `docs/qa/<run>.json`. The QA session makes no commit and no PR.
- Evidence handoff: Authorized transfer actor is the coordinator via `scp` from `mini`. Durable relay folder on the coordinator machine: `$HOME/projects/.qa-evidence/nicely/<run>/`, outside worktrees and caches. Recipient machine: `om1`. Confirm that the delivered transcripts and run record are readable there.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{"id": "E03-QA1", "verifies": ["E03-T01", "E03-T02", "E03-T03"], "needs": []}
```

### E04: Ship core ncly log commands, spec lockstep, and verify-nicely updates → #588

- Traces: [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC4, FR-08, FR-09, NFR-02, NFR-04, NFR-05
- Executor: agent
- Problem (CMO): Users and agents cannot inspect recent local logs, generate scrubbed GitHub issue reports, or clear local history through `ncly`. Neither the bundled `nicely` skill nor `verify-nicely` covers local logging.
- Outcome (FMO): `ncly log recent`, `ncly log report`, and `ncly log clear` ship in core with full spec lockstep (`D085-log`), schemas, i18n catalog entries, bundled `nicely` skill guidance, and a `verify-nicely` feature guide.

#### E04-T05: Split core-spec.md into per-command files under docs/north-star/core-spec/ → #616

- Kind: chore · Executor: agent · State: todo
- Today: `docs/north-star/core-spec.md` is 38,198 bytes, exceeding the 10,000-byte file cap in `tools/cmd/plan/limits.go`. Any PR that adds `ncly log` directly to `core-spec.md` fails `just limits`. Over 50 repository documents link to `#ncly-describe`, `#ncly-run`, `#ncly-doctor`, `#required-programs`, `#required-keys`, `#ncly-auth`, and `#command-tree` anchors in `core-spec.md`.
- After: Whole sections move verbatim into `docs/north-star/core-spec/` (`describe.md`, `run.md`, `doctor.md`, `doctor-requirements.md`, `auth.md`, `auth-grants.md`), each under 10,000 bytes. `docs/north-star/core-spec.md` stays under 3,500 bytes, retains `## Command tree`, `## ncly completion`, `## Examples`, and stub link headings for every existing anchor so all existing links and `spec_test.go` stay green with zero behavior change.
- Traces: [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), FR-09, NFR-05
- Contract: Pure structural Markdown split of `docs/north-star/core-spec.md` into `docs/north-star/core-spec/*.md` preserving all existing heading anchors and `## Command tree`
- Acceptance:
  - [ ] `docs/north-star/core-spec.md` and each new file in `docs/north-star/core-spec/` (`describe.md`, `run.md`, `doctor.md`, `doctor-requirements.md`, `auth.md`, `auth-grants.md`) are each under 10,000 bytes.
  - [ ] `docs/north-star/core-spec.md` retains `## Command tree`, `## ncly completion`, `## Examples`, and stub headings with relative links for every moved section (`#ncly-describe`, `#ncly-run`, `#ncly-doctor`, `#required-programs`, `#required-keys`, `#ncly-auth`).
  - [ ] `go test ./internal/cli -run TestCommandsAgreeWithTheSpec`, `just test-docs`, and `just limits --base origin/main` exit 0 with zero behavioral changes.
- Verify: `just check`
- Out of scope: Adding `ncly log` to the command tree or creating `docs/north-star/core-spec/log.md` (E04-T01)
- Traps: Want: Move existing sentences verbatim in one split commit so `limits.go` recognizes prior sentences and every link stays intact. Not: Editing frozen history docs or changing command semantics during the split.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E04-T05",
  "blocked_by": [],
  "needs": [],
  "touches": [
    "docs/north-star/core-spec.md",
    "docs/north-star/core-spec/describe.md",
    "docs/north-star/core-spec/run.md",
    "docs/north-star/core-spec/doctor.md",
    "docs/north-star/core-spec/doctor-requirements.md",
    "docs/north-star/core-spec/auth.md",
    "docs/north-star/core-spec/auth-grants.md"
  ]
}
```

#### E04-T01: Reserve the log domain and specify ncly log commands in core-spec and architecture → #605

- Kind: chore · Executor: agent · State: todo
- Today: `docs/north-star/architecture.md` and `internal/cli/root.go` (`reservedNames`) do not reserve `log`. `docs/north-star/core-spec.md` does not specify `ncly log recent`, `report`, or `clear`, and `internal/cli/spec_test.go` has `active = ""`.
- After: `architecture.md` and `root.go` reserve `log`. `core-spec.md` adds `log recent|report|clear` with permanent marker `D085-log` and links `docs/north-star/core-spec/log.md` (which specifies flags, JSON schemas, and 2 to 5 examples per subcommand). `spec_test.go` sets `active = "D085-log"`, and `docs/north-star/rules/session.md` (`W03`) links the new privacy tests.
- Traces: [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), FR-09, NFR-05
- Contract: `core-spec.md` (`D085-log` command tree entry and link), `docs/north-star/core-spec/log.md`, `architecture.md` domain table, `reservedNames`, and `spec_test.go` `active = "D085-log"`
- Acceptance:
  - [ ] `docs/north-star/core-spec.md` adds `log recent|report|clear` with permanent marker `D085-log` (zero wave IDs) and links `docs/north-star/core-spec/log.md`.
  - [ ] `docs/north-star/core-spec/log.md` specifies `ncly log recent`, `ncly log report`, and `ncly log clear` flags, JSON schemas, and 2 to 5 examples for each subcommand within 10,000 bytes.
  - [ ] `docs/north-star/architecture.md` adds `log` as a `core` row in `Domains and commands`, `internal/cli/root.go` adds `"log"` to `reservedNames`, and `docs/north-star/rules/session.md` updates `W03`.
  - [ ] `go test ./internal/cli -run 'TestReservedNamesAgreeWithTheDomainTable|TestCommandsAgreeWithTheSpec'`, `just test-docs`, and `just limits --base origin/main` exit 0.
- Verify: `just check`
- Out of scope: Splitting existing `core-spec.md` sections (E04-T05), implementing `ncly log` handlers (E04-T02), and flipping `"D085-log"` into `shipped` (E04-T03)
- Traps: Want: Use permanent marker `D085-log` and keep every new prose sentence within 25 words for `just limits`. Not: Writing wave ID `W26` inside `core-spec.md`.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E04-T01",
  "blocked_by": [
    {"id": "E02-T04", "why": "touches: both tasks edit internal/cli/root.go"},
    {"id": "E04-T05", "why": "touches: E04-T05 splits core-spec.md below the 10,000-byte limits cap before E04-T01 adds ncly log"}
  ],
  "needs": [],
  "touches": [
    "docs/north-star/core-spec.md",
    "docs/north-star/core-spec/log.md",
    "docs/north-star/architecture.md",
    "docs/north-star/rules/session.md",
    "internal/cli/root.go",
    "internal/cli/spec_test.go"
  ]
}
```

#### E04-T02: Implement ncly log recent, report, and clear handlers, schemas, and i18n catalog → #607

- Kind: feature · Executor: agent · State: todo
- Today: Core has no command handlers, JSON schemas, or `en.toml` catalog strings for `ncly log recent`, `ncly log report`, or `ncly log clear`.
- After: `internal/cli/log.go`, four embedded JSON schemas, `internal/cli/locales/en.toml`, and `internal/cli/log_test.go` implement all three `ncly log` subcommands. Human output reuses existing `sdk/tui` helpers verbatim, `log report` filters `--doctor` and scrubs text, and `log clear` enforces `--dry-run`, `--force`, and 500 ms lock contention.
- Traces: [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), SC4, FR-08, NFR-02, NFR-04
- Contract: `ncly log recent [--errors-only] [--provider <slug>] [--limit <N>] [--json]`, `ncly log report [<invocation-id>] [--doctor] [--json]`, and `ncly log clear [--dry-run] [--force] [--json]`
- Acceptance:
  - [ ] `go test ./internal/cli -run TestLogRecent` proves filtering by `--errors-only`, `--provider`, and `--limit` reads across `history.jsonl` and `history.1.jsonl` in both JSON and human modes.
  - [ ] `go test ./internal/cli -run TestLogReport` passes. `log report` omits `run_id`, collapses `custom` providers, filters `--doctor` (including `auth.grants` `GRANT_UNUSED`), runs the RE2 scrubber, never posts to GitHub, and prints a review reminder.
  - [ ] `go test ./internal/cli -run TestLogClear` passes. `--dry-run` keeps files, non-interactive without `--force` exits 2 (`CONFIRMATION_REQUIRED`), `--force` deletes history files, and 500 ms lock contention exits 75 (`TEMPORARY`).
  - [ ] Every new user-facing string lives in `internal/cli/locales/en.toml` with a description, and human output reuses existing `sdk/tui` helpers verbatim.
- Verify: `just check`
- Out of scope: Wiring `addLog` into `root.go`, `describe.go`, and golden scenarios (E04-T03)
- Traps: Want: Reuse existing `sdk/tui` helpers verbatim so no mockup gate is triggered. Not: Inventing a new custom TUI layout without a published HTML mockup.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E04-T02",
  "blocked_by": [
    {"id": "E03-T01", "why": "contract: handlers read and clear logs/history.jsonl via log_store.go"},
    {"id": "E03-T02", "why": "contract: log report applies RE2 scrubber and structured doctor filter"},
    {"id": "E04-T01", "why": "contract: core-spec.md defines log command flags and schemas"}
  ],
  "needs": [],
  "touches": [
    "internal/cli/log.go",
    "internal/cli/log_recent_schema.json",
    "internal/cli/log_report_schema.json",
    "internal/cli/log_clear_schema.json",
    "internal/cli/log_clear_dry_run_schema.json",
    "internal/cli/log_test.go",
    "internal/cli/locales/en.toml"
  ]
}
```

#### E04-T03: Wire ncly log into CLI root, describe, goldens, shipped spec test, and scenarios → #608

- Kind: feature · Executor: agent · State: todo
- Today: `internal/cli/root.go` and `internal/cli/describe.go` do not mount `ncly log`, `spec_test.go` keeps `"D085-log"` in `active`, and no end-to-end testscript scenario drives `ncly log recent`, `report --doctor`, or `clear`.
- After: `root.go` and `describe.go` mount `ncly log recent|report|clear`, and `"D085-log"` moves into `shipped` (`active = ""`). Golden scenarios `describe_list.txtar` and `help.txtar` match, and new scenarios prove every command and privacy boundary end to end.
- Traces: [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC3, SC4, FR-08, FR-09, NFR-02, NFR-04, NFR-05
- Contract: Wired `ncly log` core commands in `root.go`, `describe.go`, and `spec_test.go` (`shipped` includes `"D085-log"`, `active = ""`)
- Acceptance:
  - [ ] `go test ./internal/cli -run TestCommandsAgreeWithTheSpec` passes with `"D085-log"` in `shipped` and `active = ""`.
  - [ ] `just scenario describe_list help` passes with `log`, `log recent`, `log report`, and `log clear` listed in sorted order.
  - [ ] `just scenario log_commands` proves `log recent`, `log report`, `log clear --dry-run`, `log clear --force`, interactive refusal without `--force`, and self-exclusion (`log clear` leaves history empty).
  - [ ] `just scenario log_report_doctor` passes. A custom provider (`private-ledger`, `WORK_PRIVATE_AUTH`), a `PATH` shadow (`ncly-qpdf`), and a retired `auth.grants` `GRANT_UNUSED` entry leak zero private identifiers in JSON or Markdown output.
- Verify: `just check`
- Out of scope: Updating bundled `nicely` skill and `verify-nicely` (E04-T04)
- Traps: Want: Verify `ncly log clear` leaves `history.jsonl` empty because control commands are excluded from observation. Not: Letting `log clear` append a new entry for itself after deleting history.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E04-T03",
  "blocked_by": [
    {"id": "E03-T03", "why": "code: scenarios verify observed records written by cli.Main"},
    {"id": "E04-T02", "why": "code: root and describe wire log handlers from internal/cli/log.go"}
  ],
  "needs": [],
  "touches": [
    "internal/cli/root.go",
    "internal/cli/describe.go",
    "internal/cli/spec_test.go",
    "testdata/script/describe_list.txtar",
    "testdata/script/help.txtar",
    "testdata/script/log_commands.txtar",
    "testdata/script/log_report_doctor.txtar"
  ]
}
```

#### E04-QA1: QA: Core ncly log CLI slice → #609

- Kind: qa · Executor: QA agent on the QA machine · State: todo · Verdict: —
- Procedure: Read $HOME/.claude/skills/rolling-wave-planning/references/qa-task.md and follow every applicable step
- Context: This intermediate QA checks the first user-visible slice of E04: `ncly log recent`, `ncly log report`, and `ncly log clear` wired into the real `ncly` CLI and `ncly describe`. Verification runs on `mini` before skill and verification-guide polish completes.
- Traces: [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC3, SC4, FR-08, NFR-02, NFR-04
- QA scenarios (≤ 8):
  - [ ] FR-08, NFR-04: Run `describe log --json`, `doctor --json`, and `log recent --json` through `just verify step "$run" log`. `describe` lists all three subcommands, and `log recent` returns the recorded `doctor` invocation.
  - [ ] FR-08, NFR-02: Invoke a failing command with a synthetic `DEMO_API_KEY` env var, then run `log report --doctor --json` and `log report --doctor`. Output omits `run_id`, redacts the synthetic key and real home path, prints the review reminder, and never contacts GitHub.
  - [ ] FR-08: Run `log clear --dry-run --json`, `NCLY_NO_INPUT=1 ncly log clear --json`, `log clear --force --json`, and `log recent --json` via `just verify`. Dry-run keeps files, non-interactive without `--force` exits 2 (`CONFIRMATION_REQUIRED`), `--force` clears files, and `log recent` is empty.
  - [ ] FR-08, NFR-02: Run a cross-task check combining `E04-T01`, `E04-T02`, and `E04-T03`. Execute `just scenario log_commands log_report_doctor describe_list help` on `mini` and confirm all four scenarios pass.
- Also check: Every verified task Acceptance item passes on the default branch. `just check` passes.
- Traps: Want: Test the real `ncly` binary through `just verify` on `mini`. Not: Repeating unit tests already checked in CI without driving the real binary.
- Output: QA report comment, verdict label, and one issue for each finding. Send the PM relay with exactly three summary lines (Scope, Verdict, and Next), scenario results, findings, and verdict. Because this slice delivers CLI commands without a graphical interface, state `no visual evidence: CLI-only nonvisual slice`.
- Record owner: Local worker or implementer on the coordinator machine. Record PR implementer: the implementer who runs required checks and opens the small record PR. Durable run root: `$HOME/projects/.qa-evidence/nicely/<run>/`. Evidence recipe: `just verify quote "$run" log`. Repository record path: `docs/qa/<run>.json`. The QA session makes no commit and no PR.
- Evidence handoff: Authorized transfer actor is the coordinator via `scp` from `mini`. Durable relay folder on the coordinator machine: `$HOME/projects/.qa-evidence/nicely/<run>/`, outside worktrees and caches. Recipient machine: `om1`. Confirm that the delivered transcripts and run record are readable there.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{"id": "E04-QA1", "verifies": ["E04-T05", "E04-T01", "E04-T02", "E04-T03"], "needs": []}
```

#### E04-T04: Teach ncly log in the bundled nicely skill and update verify-nicely → #610

- Kind: chore · Executor: agent · State: todo
- Today: The bundled `nicely` skill (`providers/skill/nicely/SKILL.md`), `README.md`, and `.agents/skills/verify-nicely/` do not mention `ncly log recent`, `ncly log report`, or `ncly log clear`.
- After: The bundled `nicely` skill teaches agents when to use `ncly log recent|report|clear`. `README.md` lists local logging in `## Status` while preserving `## Privacy` until W27. `.agents/skills/verify-nicely/` adds `features/log.md` and its index entry under `maintain-verification-skill`.
- Traces: [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), FR-09, NFR-05
- Contract: `providers/skill/nicely/SKILL.md`, `providers/skill/spec/nicely.md`, `.agents/skills/verify-nicely/SKILL.md`, `.agents/skills/verify-nicely/features/README.md`, `.agents/skills/verify-nicely/features/log.md`, `README.md`
- Acceptance:
  - [ ] `providers/skill/nicely/SKILL.md` and `providers/skill/spec/nicely.md` teach `ncly log recent`, `ncly log report`, and `ncly log clear`, and `go test ./providers/skill/...` passes.
  - [ ] `.agents/skills/verify-nicely/features/log.md` specifies real-binary steps and end states for `ncly log`, and is indexed in `features/README.md` and `.agents/skills/verify-nicely/SKILL.md`.
  - [ ] `README.md` adds a concise `## Status` bullet for `ncly log` without changing the `## Privacy` telemetry statement before W27.
  - [ ] `just test-docs` and `just limits --base origin/main` exit 0.
- Verify: `just check`
- Out of scope: Updating `README.md` `## Privacy`, `docs/telemetry.md`, or `ncly telemetry` skill entries (W27)
- Traps: Want: Keep `providers/skill/nicely/SKILL.md` focused on when to call `ncly log` rather than copying flag tables from `ncly describe`. Not: Changing `README.md` `## Privacy` before W27 ships outbound telemetry.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "E04-T04",
  "blocked_by": [
    {"id": "E04-T03", "why": "code: verify-nicely feature guide and nicely skill verify the wired ncly log commands"}
  ],
  "needs": [],
  "touches": [
    "providers/skill/nicely/SKILL.md",
    "providers/skill/spec/nicely.md",
    ".agents/skills/verify-nicely/SKILL.md",
    ".agents/skills/verify-nicely/features/README.md",
    ".agents/skills/verify-nicely/features/log.md",
    "README.md"
  ]
}
```

#### E04-QA2: QA: Ship core ncly log commands, spec lockstep, and verify-nicely updates → #611

- Kind: qa · Executor: QA agent on the QA machine · State: todo · Verdict: —
- Procedure: Read $HOME/.claude/skills/rolling-wave-planning/references/qa-task.md and follow every applicable step
- Context: This final epic QA verifies the complete E04 outcome on `mini`. A fresh agent discovers `ncly log` through `ncly skill view nicely`, drives every command via `.agents/skills/verify-nicely/features/log.md`, and confirms full spec and documentation alignment.
- Traces: [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC4, FR-08, FR-09, NFR-02, NFR-04, NFR-05
- QA scenarios (≤ 8):
  - [ ] FR-09: Run `just verify step "$run" log skill view nicely --json`. Output includes guidance for `ncly log recent`, `ncly log report`, and `ncly log clear`, and writes strictly 1 entry in `history.jsonl`.
  - [ ] FR-08, FR-09, NFR-02: Follow every step in `.agents/skills/verify-nicely/features/log.md` from start to cleanup on `mini`. Every command exits with its documented code, and `just verify quote "$run" log` leaks zero real home paths or secrets.
  - [ ] FR-09, NFR-05: Run `uv run --no-project --python 3.12 just check` on `mini`. `spec_test.go` (`D085-log` in `shipped`), `compat_observability_test.go`, `test-docs`, `gitleaks`, and `limits` all exit 0 without any Cloudflare token.
  - [ ] FR-08, FR-09, NFR-04: Run a cross-task check combining `E04-T05` and `E04-T01` through `E04-T04`. Drive `ncly describe log --json`, `ncly log recent --errors-only --json`, `ncly log report --doctor`, and `ncly log clear --force --json`. Confirm runtime output matches `core-spec.md` and `core-spec/log.md`, the `nicely` skill, and `verify-nicely`.
- Also check: Every verified task Acceptance item passes on the default branch. `just check` passes.
- Traps: Want: Drive the exact documented `verify-nicely` `log` feature procedure from scratch on `mini`. Not: Skipping cleanup after capturing quoted transcripts.
- Output: QA report comment, verdict label, and one issue for each finding. Send the PM relay with exactly three summary lines (Scope, Verdict, and Next), scenario results, findings, and verdict. Because this epic delivers CLI commands and docs without a graphical interface, state `no visual evidence: CLI-only nonvisual epic`.
- Record owner: Local worker or implementer on the coordinator machine. Record PR implementer: the implementer who runs required checks and opens the small record PR. Durable run root: `$HOME/projects/.qa-evidence/nicely/<run>/`. Evidence recipe: `just verify quote "$run" log`. Repository record path: `docs/qa/<run>.json`. The QA session makes no commit and no PR.
- Evidence handoff: Authorized transfer actor is the coordinator via `scp` from `mini`. Durable relay folder on the coordinator machine: `$HOME/projects/.qa-evidence/nicely/<run>/`, outside worktrees and caches. Recipient machine: `om1`. Confirm that the delivered transcripts and run record are readable there.
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{"id": "E04-QA2", "verifies": ["E04-T05", "E04-T01", "E04-T02", "E04-T03", "E04-T04"], "needs": []}
```

## Demo

#### W26-DEMO: Demo: local-logging-foundation → #612

- Kind: demo · Executor: agent · State: todo
- Procedure: Read $HOME/.claude/skills/rolling-wave-planning/references/demo-task.md and follow every step
- Today: This wave is the first Rolling Wave Planning wave for Nicely observability. The PM has not seen a previous wave demo.
- After:
  - A user runs normal and failing `ncly` commands, then inspects them with `ncly log recent` and `ncly log recent --errors-only --json` (journey `log-recent`)
  - A user runs `ncly log report --doctor` to generate a scrubbed, reviewable GitHub issue bundle with private paths and custom provider details collapsed (journey `log-report-doctor`)
  - A user previews deletion with `ncly log clear --dry-run` and clears local history with `ncly log clear --force`, leaving `ncly log recent` empty (journey `log-clear`)
- Acceptance:
  - [ ] The demo folder `$HOME/projects/.demos/nicely/W26-local-logging-foundation/` holds `W26-01-log-recent`, `W26-02-log-report-doctor`, and `W26-03-log-clear` in viewing order.
  - [ ] `docs/demos/W26-local-logging-foundation.md` and its line in `docs/demos/README.md` exist, and the record gives the QA verdict of each change or `pending`.
- Verify: `just check`
- Ready review: Product Owner, 2026-12-10, plan checks pass

```json
{
  "id": "W26-DEMO",
  "blocked_by": [
    {"id": "E01-T01", "why": "the demo shows the work of the wave"},
    {"id": "E01-T02", "why": "the demo shows the work of the wave"},
    {"id": "E01-T03", "why": "the demo shows the work of the wave"},
    {"id": "E01-T04", "why": "the demo shows the work of the wave"},
    {"id": "E02-T01", "why": "the demo shows the work of the wave"},
    {"id": "E02-T02", "why": "the demo shows the work of the wave"},
    {"id": "E02-T03", "why": "the demo shows the work of the wave"},
    {"id": "E02-T04", "why": "the demo shows the work of the wave"},
    {"id": "E03-T01", "why": "the demo shows the work of the wave"},
    {"id": "E03-T02", "why": "the demo shows the work of the wave"},
    {"id": "E03-T03", "why": "the demo shows the work of the wave"},
    {"id": "E04-T05", "why": "the demo shows the work of the wave"},
    {"id": "E04-T01", "why": "the demo shows the work of the wave"},
    {"id": "E04-T02", "why": "the demo shows the work of the wave"},
    {"id": "E04-T03", "why": "the demo shows the work of the wave"},
    {"id": "E04-T04", "why": "the demo shows the work of the wave"}
  ],
  "needs": [],
  "touches": ["docs/demos/**"]
}
```

## Discoveries

## Changes since original plan

## Learnings

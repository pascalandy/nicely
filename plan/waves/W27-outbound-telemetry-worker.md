---
id: W27
project: NCLY
status: planned
label: wave:W27
skill_version: "4.5.0"
executor: human
---

# W27: outbound-telemetry-worker

## Goal

Livrer la télémétrie produit sortante pseudonyme (`ncly telemetry status|inspect|reset-id`), le spool atomique et le flusher détaché `ncly-telemetry-flush`, le proxy Cloudflare Worker Alchemy v2 dans `infra/telemetry/` vers PostHog Cloud US, les vérifications CI sans jeton et la documentation publique.

## Exit criteria

- [ ] SC5 : `ncly telemetry status|inspect|reset-id`, la porte de préavis interactif `notice-pending`, les garde-fous `DO_NOT_TRACK`, CI, dev-build et owned-runs, le spool atomique (`<= 500` fichiers), `install_id` UUIDv4 atomique et `ncly-telemetry-flush` (délai max 4 s, fichiers `telemetry/last_flush` et `telemetry/retry_after` distincts) passent la matrice de concurrence, de cooldown et de zéro régression (§8.3–§8.5) sur Linux (`om1`) et macOS (`mini`).
- [ ] SC6 : Le proxy Cloudflare Worker Alchemy v2 dans `infra/telemetry/` valide chaque événement individuellement, applique `Cloudflare.RateLimit` avant retrait IP, transmet vers PostHog Cloud US (`$process_person_profile: false`, `$geoip_disable: true`, `$ip: null`) avec acquittement strict, passe `just check-infra` sans jeton Cloudflare (y compris l'assertion allowlists Worker >= CLI), et la documentation publique (`docs/telemetry.md`, `README.md`, `vision.md`, `programs-that-ncly-runs.md`, `providers.md`, skill `nicely`) reflète exactement le système livré.

## Epics

### E05: Provision Cloudflare domain, PostHog US project, vault secrets, and verify Alchemy v2 stack → #589

- Traces: [BC §3.4](../00-business-case.md#34-télémétrie-sortante-et-worker-cloudflare-w27), [BC §5](../00-business-case.md#5-contraintes-et-décisions-de-gouvernance), SC5, SC6, FR-10, NFR-02, NFR-05
- Executor: human
- Problem (CMO): Nicely has no Cloudflare ingest domain, no PostHog Cloud US project, no vaulted credentials in `fnox`, and no verified Alchemy v2 build pin for `infra/telemetry/`. Without these prerequisites, neither the Worker nor the CLI ingest URL can be finalized or deployed.
- Outcome (FMO): The PM has selected the Cloudflare domain, created the PostHog Cloud US project, and stored `POSTHOG_API_KEY`, `CLOUDFLARE_API_TOKEN`, `CLOUDFLARE_ACCOUNT_ID`, and any state-store credentials in `fnox`. An Alchemy v2 spike has verified exact pinned versions, tokenless Worker dry-build, `Config.Redacted`, `Cloudflare.RateLimit`, and `Cloudflare.state()`.

### E06: Build auditable Cloudflare Worker ingest proxy and tokenless CI checks → #590

- Traces: [BC §3.4](../00-business-case.md#34-télémétrie-sortante-et-worker-cloudflare-w27), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), [BC §5](../00-business-case.md#5-contraintes-et-décisions-de-gouvernance), SC6, FR-15, FR-16, NFR-02, NFR-05
- Executor: agent
- Problem (CMO): Nicely has no public, auditable ingest proxy between `ncly` and PostHog Cloud US. CI runs no TypeScript typecheck, unit tests, or allowlist-superset check for `infra/telemetry/`.
- Outcome (FMO): `infra/telemetry/` implements the Alchemy v2 Cloudflare Worker enforcing a 64 KB cap, per-event validation, and selective `custom` collapse returning `200 {accepted, collapsed, dropped}`. The Worker enforces edge `Cloudflare.RateLimit`, `INGEST_DISABLED=1`, and strict PostHog Cloud US `/batch/` forwarding with `$process_person_profile: false`, `$geoip_disable: true`, and `$ip: null`. `tools/cmd/plan/limits.go` skips `pnpm-lock.yaml`, `.github/workflows/check.yml` pins Node and `pnpm` by SHA, and `scripts/check.sh` runs tokenless `just check-infra` including the Worker >= CLI allowlist check.

### E07: Queue atomic telemetry events and deliver them through detached ncly-telemetry-flush → #591

- Traces: [BC §3.4](../00-business-case.md#34-télémétrie-sortante-et-worker-cloudflare-w27), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC5, FR-11, FR-12, FR-13, NFR-01, NFR-02, NFR-03, NFR-04
- Executor: agent
- Problem (CMO): Core neither queues pseudonymous `command.finished` events nor delivers them asynchronously with `notice-pending`, opt-out guards, crash-safe concurrency, and bounded retry cooldowns.
- Outcome (FMO): Core writes atomic UUIDv7 spool files capped at 500 and publishes UUIDv4 `install_id` atomically via `os.Link`. Core enforces `DO_NOT_TRACK`, `NCLY_NO_TELEMETRY`, 13 CI variables, dev-build guards, `notice-pending`, and loopback `NCLY_TEST_TELEMETRY_ENDPOINT` (`cli.version == ""` only). `ncly-telemetry-flush` keeps `telemetry/last_flush` and `telemetry/retry_after` separate, uses non-blocking `flush.lock`, purges stale IDs, and sends 25-event, 32 KB batches within 4 s. `"telemetry"` joins `reservedNames` before or alongside registering `"ncly-telemetry-flush": testNcly` in `cmd/ncly/script_test.go`. Automated tests prove 50 unique UUIDv7 events across received plus remaining spool (or 503 during the parallel spool burst), at most one concurrent HTTP sender, and 5-minute cooldown enforcement after failure.

### E08: Ship ncly telemetry commands, first-run notices, public docs, and verification updates → #592

- Traces: [BC §3.4](../00-business-case.md#34-télémétrie-sortante-et-worker-cloudflare-w27), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC5, SC6, FR-12, FR-14, FR-16, NFR-02, NFR-04, NFR-05
- Executor: agent
- Problem (CMO): Users and agents lack CLI commands, installer notices, and public privacy documentation to inspect, opt out of, or reset outbound telemetry.
- Outcome (FMO): `ncly telemetry status`, `inspect`, and `reset-id` ship in core with `D085-telemetry` lockstep in `core-spec.md` and `spec_test.go`. First-run interactive TTY notice, Homebrew caveats, and `scripts/install.sh` inform users before telemetry activates. `docs/telemetry.md`, `README.md`, `vision.md`, `programs-that-ncly-runs.md`, `providers.md`, the bundled `nicely` skill, and `.agents/skills/verify-nicely/` document and verify the shipped telemetry behavior.

## Discoveries

## Changes since original plan

## Learnings

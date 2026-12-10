# NCLY : Playbook QA

Verification skill: `verify-nicely`

## Requirements

| ID | Requirement | Source |
|---|---|---|
| FR-01 | Config `*bool` (`log`, `telemetry`), interrupteurs sans drapeau `NCLY_NO_LOG`/`NCLY_NO_TELEMETRY` (`D066`), préséance et `State` vide en no-op | [BC §3.1](00-business-case.md#31-contrôles-de-configuration-variables-denvironnement-et-isolation), SC1 |
| FR-02 | Isolation des exécutions possédées (`owned_run.go`), harnais (`predicts.go`, `scriptcmds_test.go`, `setupHome`), scripts (`verify.sh`, `release-check.sh`, `release-verify.sh`) et amendement `--dry-run` | [BC §3.1](00-business-case.md#31-contrôles-de-configuration-variables-denvironnement-et-isolation), SC1 |
| FR-03 | Point d'observation unique dans `internal/cli/root.go` sur le `contract.Outcome` final (`FinishOutcome`, `auth status`, `doctor`, `ProviderAnswer`, `protocol_rule`) | [BC §3.2](00-business-case.md#32-point-dobservation-unique-exclusions-et-listes-blanches-officielles), SC2 |
| FR-04 | Exclusions (`NCLY_INTERNAL_DESCRIBE=1`, `--help`, `--version`, complétion, `log`, `telemetry`, flusher) et observation des sous-appels Codex de `ncly agent run` | [BC §3.2](00-business-case.md#32-point-dobservation-unique-exclusions-et-listes-blanches-officielles), SC2 |
| FR-05 | Listes blanches officielles compilées (y compris `skill` warnings/enum, `<slug>.<program>` et `<slug>.status`) et classification fail-closed (`official` uniquement sous `extensions/`, sinon `custom`/`unknown`) | [BC §3.2](00-business-case.md#32-point-dobservation-unique-exclusions-et-listes-blanches-officielles), SC3 |
| FR-06 | Journal local structuré `logs/history.jsonl` (`0600`, schéma v1, `Printer.Tag()`, verrou 100 ms, rotation 2 fichiers 1 Mo, échecs passifs ignorés) | [BC §3.3](00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), SC1 |
| FR-07 | Nettoyeur RE2 pur Go (sans lookaround Perl, fixtures compatibles `.gitleaks.toml`) et filtrage structuré `--doctor` avant rendu (y compris `auth.grants` structuré seul) | [BC §3.3](00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), SC3 |
| FR-08 | Commandes cœur `ncly log recent`, `ncly log report` et `ncly log clear` (`--dry-run`, `--force`, verrou 500 ms -> exit 75, i18n, `sdk/tui`) | [BC §3.3](00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), SC4 |
| FR-09 | Alignement des specs (`D085-log`), tests lockstep (`spec_test.go`, `compat_test.go`, goldens), skill `nicely` et mise à jour de `verify-nicely` | [BC §3.3](00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), SC4 |
| FR-10 | Prérequis humains `W27` (domaine Cloudflare, PostHog US, secrets `fnox`) et spike Alchemy v2 | [BC §3.4](00-business-case.md#34-télémétrie-sortante-et-worker-cloudflare-w27), SC5, SC6 |
| FR-11 | Spool atomique (`<= 500` fichiers, temp+rename), `install_id` UUIDv4 atomique (`os.Link`) haché SHA-256 et schéma `command.finished` | [BC §3.4](00-business-case.md#34-télémétrie-sortante-et-worker-cloudflare-w27), SC5 |
| FR-12 | Porte `notice-pending` (TTY, Homebrew, `install.sh`), `DO_NOT_TRACK`, 13 variables CI, garde dev-build et hook loopback `NCLY_TEST_TELEMETRY_ENDPOINT` | [BC §3.4](00-business-case.md#34-télémétrie-sortante-et-worker-cloudflare-w27), SC5 |
| FR-13 | Flusher détaché `ncly-telemetry-flush`, fichiers `last_flush` et `retry_after` séparés, `flush.lock`, purge TTL/stale-ID, lots <= 25 / <= 32 Ko, délai 4 s | [BC §3.4](00-business-case.md#34-télémétrie-sortante-et-worker-cloudflare-w27), SC5 |
| FR-14 | Commandes cœur `ncly telemetry status`, `inspect` et `reset-id` (`D085-telemetry`) | [BC §3.4](00-business-case.md#34-télémétrie-sortante-et-worker-cloudflare-w27), SC5 |
| FR-15 | Worker Cloudflare Alchemy v2 dans `infra/telemetry/` (64 Ko, validation par événement, `RateLimit`, `INGEST_DISABLED=1`, PostHog US strict) | [BC §3.4](00-business-case.md#34-télémétrie-sortante-et-worker-cloudflare-w27), SC6 |
| FR-16 | CI `just check-infra` sans jeton (allowlist Worker >= CLI), `limits.go` (`pnpm-lock.yaml`), `docs/telemetry.md` et docs publiques | [BC §3.4](00-business-case.md#34-télémétrie-sortante-et-worker-cloudflare-w27), SC6 |
| NFR-01 | Zéro dépendance Go externe dans `go.mod` et compilation RE2 stdlib Go | [BC §4](00-business-case.md#4-exigences-non-fonctionnelles), SC1 |
| NFR-02 | Zéro fuite de secret, clé, chemin utilisateur ou identifiant privé et `just gitleaks` vert | [BC §4](00-business-case.md#4-exigences-non-fonctionnelles), SC3 |
| NFR-03 | Sûreté concurrentielle sur 50 appels parallèles (`history.jsonl`, 50 événements UUIDv7 uniques, `install_id`, course `reset-id`, cooldown 5 min) | [BC §4](00-business-case.md#4-exigences-non-fonctionnelles), SC1, SC5 |
| NFR-04 | Zéro régression de contrat `--json`, sortie non ralentie par endpoint injoignable, p95 `log` mesuré, compatibilité macOS/Linux | [BC §4](00-business-case.md#4-exigences-non-fonctionnelles), SC1, SC5 |
| NFR-05 | Compatibilité de schémas (`compat_test.go`), respect `just limits` et `just check`/`just signoff` sans jeton Cloudflare | [BC §4](00-business-case.md#4-exigences-non-fonctionnelles), SC4, SC6 |

## Environments

| Name | Machine | Access | Tools |
|---|---|---|---|
| qa | `mini` (macOS QA host) | `ssh mini` (résolu via le skill `fleet`, fichier `fleet.toml`) | `go`, `just`, `uv`, `git`, `gh`, `gitleaks`, `tmux` |
| dev | `om1` (Linux reference host) | local | `go`, `just`, `uv`, `git`, `gh`, `gitleaks`, `dbus-run-session`, `gnome-keyring-daemon` |

## Steps

| Step | After | Command or tool | Machine | Expected result |
|---|---|---|---|---|
| prepare | — | `git fetch origin && git checkout origin/main` (worktree QA dédié sur `mini`) | qa | HEAD égal à `origin/main`, arbre propre |
| launch | prepare | `run="$(just verify)"` | qa | `$run/scratch/bin/ncly` existe |
| doctor | launch | `just verify step "$run" doctor --version && just verify step "$run" doctor doctor` | qa | version correspond à `evidence/commit.txt`, `doctor` sort 0 |
| check-suite | prepare | `uv run --no-project --python 3.12 just check` | qa | sortie 0, zéro échec ni fuite `gitleaks` |
| drive-log | doctor | `just verify step "$run" log ...` (scénarios `features/log.md` et matrice `BC §7`) | qa | chaque scénario `FR-01`..`FR-09` et `NFR-01`..`NFR-05` passe |
| evidence | drive-log | `just verify quote "$run" log` | qa | transcriptions nettoyées sauvegardées sous `$HOME/projects/.qa-evidence/nicely/<run>/` |
| cleanup | evidence | `just verify cleanup "$run"` | qa | `$run/scratch` et `$run/build` supprimés, `$run/evidence/` préservé |

## Demo

- Folder: `$HOME/projects/.demos/nicely/WNN-<slug>/`, hors worktrees et caches
- Recipe: capture terminale guidée (`ncly` en sortie texte réelle ou enregistrement terminal converti en MP4 via `ffmpeg`) pour chaque parcours utilisateur listé dans `After`
- Video format: 1920x1080, H.264 (`.mp4`) pour tout parcours interactif filmé; sortie terminale textuelle horodatée en complément
- Record: `docs/demos/WNN-<slug>.md`, créé à la première vague depuis un modèle `docs/demos/TEMPLATE.md`
- Index: `docs/demos/README.md`, une ligne par vague : date, démo ou "no demo", lien vers le dossier de démo

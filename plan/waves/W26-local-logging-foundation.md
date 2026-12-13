---
id: W26
project: NCLY
status: planned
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

### E02: Capture every final command outcome with fail-closed official allowlists → #586

- Traces: [BC §3.2](../00-business-case.md#32-point-dobservation-unique-exclusions-et-listes-blanches-officielles), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC2, SC3, FR-03, FR-04, FR-05, NFR-01, NFR-02, NFR-04
- Executor: agent
- Problem (CMO): `internal/cli/root.go` discards structured outcomes after printing answers. `skill` omits manifest warning declarations. Core has no compiled per-slug allowlists or provenance checks to separate official providers from custom or shadowed binaries.
- Outcome (FMO): Core observes every final `contract.Outcome` once in `internal/cli/root.go`. Core preserves Codex sub-agent calls inside `ncly agent run` without double-counting `ncly skill`. Core classifies every provider fail-closed against compiled official allowlists.

### E03: Store rotated local history safely and scrub exported diagnostic reports → #587

- Traces: [BC §3.2](../00-business-case.md#32-point-dobservation-unique-exclusions-et-listes-blanches-officielles), [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC1, SC3, FR-04, FR-06, FR-07, NFR-01, NFR-02, NFR-03, NFR-04, NFR-05
- Executor: agent
- Problem (CMO): Observed invocation records are not written to disk. Concurrent calls lack a bounded locked JSONL store. Nicely has no pure-Go RE2 scrubber or structured `--doctor` filter to strip secrets and custom identifiers before export.
- Outcome (FMO): Core writes structured metadata to locked, 2-file size-rotated `logs/history.jsonl` with measured low latency. The pure-Go RE2 scrubber and structured `--doctor` filter remove secrets, private paths, and custom provider identifiers while keeping `just gitleaks` green.

### E04: Ship core ncly log commands, spec lockstep, and verify-nicely updates → #588

- Traces: [BC §3.3](../00-business-case.md#33-stockage-local-log-nettoyage-re2-et-commandes-ncly-log), [BC §4](../00-business-case.md#4-exigences-non-fonctionnelles), [BC §7](../00-business-case.md#7-matrice-de-vérification-empirique), SC4, FR-08, FR-09, NFR-02, NFR-04, NFR-05
- Executor: agent
- Problem (CMO): Users and agents cannot inspect recent local logs, generate scrubbed GitHub issue reports, or clear local history through `ncly`. Neither the bundled `nicely` skill nor `verify-nicely` covers local logging.
- Outcome (FMO): `ncly log recent`, `ncly log report`, and `ncly log clear` ship in core with full spec lockstep (`D085-log`), schemas, i18n catalog entries, bundled `nicely` skill guidance, and a `verify-nicely` feature guide.

## Discoveries

## Changes since original plan

W26 est suspendue pendant W27B sur décision du PM ([D008](../decisions.md#d008-prioritize-w27b-and-pause-w26)).
Les [22 briefs et leurs numéros](../suspended/W26-local-logging-foundation.md) et le [graphe original](../suspended/W26-local-logging-foundation.graph.json) restent disponibles pour la reprise.
Le statut historique du graphe ne donne aucune autorisation de démarrage.

## Learnings

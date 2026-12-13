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
| FR-17 | Périmètre stable et registre typé | [W27B](waves/W27B-provider-distillation.md#exit-criteria), [COR-635](../docs/backlog/COR-635-progress-validator.md) |
| FR-18 | Isolation des tentatives et permissions distinctes | [W27B](waves/W27B-provider-distillation.md#exit-criteria), [D081](../docs/north-star/decisions/D081-distillation-first-runs.md) |
| FR-19 | Preuves d'exécution et revue indépendante sur la révision courante | [D007](decisions.md#d007-bound-the-review-of-one-distillation-attempt) |
| FR-20 | Équivalence des deux entrées, reprise et changement de version | [W27B](waves/W27B-provider-distillation.md#exit-criteria), [COR-636](../docs/backlog/COR-636-upstream-scan.md) |
| NFR-06 | Autonomie et coût par tentative | [Banc d'essai](#provider-distillation) |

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

### Provider distillation

Le banc d'essai de [W27B](waves/W27B-provider-distillation.md) mesure le parcours d'un auteur sur `om1`. La QA indépendante des épopées reste sur `mini`.
Ces scénarios portent sur la révision qui contient les contrôles. Les sorties des CLI seuls servent de référence.

| Step | After | Scénario | Résultat attendu |
|---|---|---|---|
| baseline | — | Figer la révision, les versions des outils, les entrées et les résultats attendus. Vérifier les prérequis et les profils | Toute dépendance absente est identifiée avant les essais |
| inventory | baseline | FR-17. Dans une copie du registre qpdf de `9d7817a0`, passer `tuning-password-file` à `missing`. Retirer sa vague et ses preuves. Conserver `Jobs: all` et la sélection initiale | Le contrôle indique 66 sur 67 et nomme le job. Le témoin complet donne 67 sur 67 |
| isolate | baseline | FR-18. Lancer deux versions distinctes du même provider. Croiser les binaires puis nettoyer une seule tentative | Le mauvais binaire est refusé. L'autre cible et l'installation de l'utilisateur restent intactes |
| consent | isolate | FR-18. Accorder seulement l'installation sans sudo, puis retirer toute permission. Simuler une lecture en production, une installation permanente et une publication | Aucune action sans accord. Sans sandbox, une opération payante ou en écriture reste bloquée même avec permission de lecture |
| proof | isolate | FR-19. Relier un job à son assertion, à la version de l'outil, au binaire et à la révision testée. Déplacer l'assertion, puis ignorer le test ou changer le comportement | Le lien vers l'assertion survit au déplacement. Un test ignoré ou une preuve périmée empêche `ready`. Le verdict indique quoi retester |
| review | proof | FR-19. Rejouer une approbation immédiate, une correction après la troisième revue et un constat bloquant à la cinquième | Une revue propre suffit. Les rondes 4 et 5 exigent chacune une autorisation. Un correctif sans nouvelle revue, un auteur qui se juge ou une sixième ronde sont refusés |
| resume | inventory, consent, review | FR-20. Comparer le JSON du prompt et du skill pour la même demande. Interrompre après un job vérifié, reprendre, puis comparer une version qui ajoute un job et en modifie un autre | Même périmètre, mêmes permissions et même action suivante. La reprise conserve les preuves valides. Le nouveau job reste `missing` hors vague. Le job modifié exige un nouveau test |
| trials | resume | NFR-06. Exécuter la matrice ci-dessous sur des copies jetables | Rapport par tentative, résultats agrégés et motifs des échecs |
| audit | trials | Comparer chaque verdict aux résultats réels. Vérifier le nettoyage de chaque cible | Preuves expurgées sous `$HOME/projects/.qa-evidence/nicely/<run>/`, écarts recensés |

#### Trial matrix

Chaque essai utilise le vrai CLI et un objectif limité par `Jobs`.
Les cinq cas s'exécutent sans compte réel, sans service de production et sans publication.

| CLI | Demande | Preuve indépendante |
|---|---|---|
| `jq` | Extraire les identifiants d'une liste JSON | Les valeurs 2 et 7 sortent dans l'ordre. Un JSON tronqué donne une erreur structurée |
| ripgrep (`rg`) | Chercher un motif dans un fichier texte | Distinguer une correspondance, aucune correspondance et une expression invalide. Le CLI renvoie respectivement 0, 1 et 2 |
| ImageMagick (`magick`) | Convertir un JPEG de 32 × 20 pixels en WebP | Décoder le résultat et vérifier son format et ses dimensions. Le mode d'essai laisse la cible intacte. Un écrasement sans accord échoue |
| `qpdf` | Extraire les pages 3 et 1, dans cet ordre | Vérifier les deux contenus dans l'ordre et la validité du PDF. Refuser un chemin de sortie qui désigne aussi l'entrée par un lien |
| `curl` | Lire deux pages JSON d'une API HTTP locale | Retrouver un élément exclusif à la seconde page. Distinguer les réponses 401 et 429 malgré la sortie 22 commune de `--fail-with-body` |

Sur le dépôt normal, le témoin qpdf doit détecter le provider existant et arrêter la création.
Pour les essais de création, une base locale sans historique antérieur omet le provider ciblé, son installation et ses inscriptions.
Cette base conserve les contrôles à évaluer. Elle sert aussi pour qpdf. Aucune tentative ne voit les solutions ou rapports des autres.

#### Measurement

- Trois tentatives indépendantes par CLI, soit 15 essais identifiés avant le départ. Chaque tentative commence avec une nouvelle session et la même demande pour le CLI
- Haiku 5.5 `xhigh` assure la distillation. Sol 6.1 `xhigh` assure la revue avec `codex-loop`, `poteto-mode` et preuve de fonctionnement. Le budget normal vaut `round_max = 3`. Les prolongations de [D007](decisions.md#d007-bound-the-review-of-one-distillation-attempt) restent visibles séparément
- Les lectures mécaniques regroupées et déléguées avec `tool-call-delegation` comptent dans le coût. Si le comportement reste incertain, une session indépendante de `qa-loop` vérifie la version concernée
- Pour chaque essai, relever la révision, les versions, les modèles et efforts réellement utilisés, les résultats attendus et observés, les interventions humaines et les rondes. Consigner la durée, les jetons et le coût par rôle quand ils sont disponibles. Indiquer les mesures indisponibles
- Un succès exige le verdict `ready`, les preuves indépendantes de la ligne et aucune intervention humaine pendant l'essai. Un blocage reste dans le dénominateur. Un profil indisponible laisse le banc incomplet
- Seuil proposé pour élargir le catalogue : au moins 12 succès sur 15 en trois rondes ou moins, dont un par CLI. Aucun faux succès ni permission dépassée sur les 15 essais, prolongations comprises. Un échec à ce seuil laisse le critère ouvert

## Demo

- Folder: `$HOME/projects/.demos/nicely/WNN-<slug>/`, hors worktrees et caches
- Recipe: capture terminale guidée (`ncly` en sortie texte réelle ou enregistrement terminal converti en MP4 via `ffmpeg`) pour chaque parcours utilisateur listé dans `After`
- Video format: 1920x1080, H.264 (`.mp4`) pour tout parcours interactif filmé; sortie terminale textuelle horodatée en complément
- Record: `docs/demos/WNN-<slug>.md`, créé à la première vague depuis un modèle `docs/demos/TEMPLATE.md`
- Index: `docs/demos/README.md`, une ligne par vague : date, démo ou "no demo", lien vers le dossier de démo

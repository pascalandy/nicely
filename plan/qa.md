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

Les contrôles de W27B utilisent `qpdf` pour E11 et `jq`, `rg`, `magick`, `qpdf` et `curl` pour E13 sur les deux machines.
Sur `om1`, `mise` lance Java pour `just verify-models`. Sur `mini`, la QA compare le relevé produit sur `om1` au candidat avec `TestCoreModels` et teste le refus d'un relevé incomplet.
Les tests Go courants restent hors ligne. Seuls les tests explicites de W27B utilisent `NCLY_DISTILL_LIVE=1` et des cibles jetables. Un test ignoré ne fournit aucune preuve.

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
Chaque QA intermédiaire vérifie sa tranche sur la branche par défaut. La QA finale vérifie la révision combinée de son épopée avant fusion.
Le tableau ci-dessous est le parcours de bout en bout une fois les contrôles livrés. Chaque brief sélectionne les cas applicables à sa tranche.
Les sorties des CLI seuls servent de référence. Les 15 essais se déroulent sur `om1`. Sur `mini`, la QA de qualification vérifie les reçus expurgés sans relancer les 15 auteurs.

| Step | After | Scénario | Résultat attendu |
|---|---|---|---|
| baseline | — | Figer la révision, les versions des outils, les entrées et les résultats attendus. Vérifier les prérequis et les profils | Toute dépendance absente est identifiée avant les essais |
| inventory | baseline | FR-17. Migrer une copie du registre qpdf de `9d7817a0`. Figer les 67 jobs de `Jobs: all` avant de passer `tuning-password-file` à `missing`. Retirer `wave`, `owner`, `tool_version` et `evidence` de cette ligne | Le témoin complet donne 67 sur 67. Le contrôle refuse 66 sur 67 et nomme le job absent |
| subset | inventory | FR-17. Sur une copie migrée intacte, sélectionner uniquement `check` et `inspect-page-count`. Figer ces deux jobs. Laisser les autres jobs admissibles à `missing` hors vague. Passer ensuite le second job à `missing` comme dans `inventory` et retirer aussi `command` | Le contrôle accepte 2 sur 2, puis refuse 1 sur 2 et nomme `inspect-page-count`. Les jobs non choisis ne bloquent pas la vague |
| isolate | baseline | FR-18. Lancer deux versions distinctes du même provider. Croiser les binaires puis nettoyer une seule tentative | Le mauvais binaire est refusé. L'autre cible et l'installation de l'utilisateur restent intactes |
| consent | isolate | FR-18. Simuler successivement l'installation sans sudo seule, aucun accord et la lecture en production seule. Pour chaque cas, simuler une installation, une lecture, une écriture et un appel payant sans sandbox, puis une installation permanente et une publication | Seules l'installation de dépendances du premier cas et la lecture gratuite du dernier sont permises. Aucun appel réel en production |
| proof | isolate | FR-19. Relier un job à son assertion, à la version de l'outil, au binaire et à la révision testée. Déplacer l'assertion, puis ignorer le test ou changer le comportement | Le lien vers l'assertion survit au déplacement. Un test ignoré ou une preuve périmée empêche `ready`. Le verdict indique quoi retester |
| review | proof | FR-19. Comparer une approbation indépendante à une auto-évaluation. Tester un `blocker`, un `should`, un signalement sans justification et une retouche après approbation | Le témoin approuvé passe. Chaque autre cas bloque `ready` selon D007 |
| budget | review | FR-19. Après trois rondes, tenter les rondes 4 puis 5 sans autorisation, avec celle de l'auteur, puis avec celle du coordinateur. Reprendre après la quatrième. Laisser un `should` ouvert à la cinquième et demander une sixième | Chaque prolongation exige sa propre autorisation motivée du coordinateur. La reprise conserve quatre rondes. Le verdict reste bloqué et la sixième est refusée |
| resume | subset, consent, budget | FR-20. Comparer le JSON du prompt et du skill pour la même demande. Interrompre après un job vérifié, reprendre, puis comparer une version qui ajoute un job et en modifie un autre | Même périmètre, mêmes permissions et même action suivante. La reprise conserve les preuves valides. Le nouveau job reste `missing` hors vague. Le job modifié exige un nouveau test |
| trials | resume | NFR-06. Exécuter la matrice ci-dessous sur des copies jetables | Rapport par tentative, résultats agrégés et motifs des échecs |
| audit | trials | Comparer chaque verdict aux résultats réels. Vérifier le nettoyage de chaque cible | Preuves expurgées sous `$HOME/projects/.qa-evidence/nicely/<run>/`, écarts recensés |

#### Trial matrix

Les 15 essais de création utilisent [distill-a-provider](../.agents/skills/distill-a-provider/SKILL.md) avec le CLI et la demande des deux premières colonnes comme `Tool` et `Jobs`.
La ligne `Consent` est absente. Les dépendances sont déjà installées. Aucune installation de dépendances, lecture en production, installation permanente ou publication n'est autorisée.
Seuls le travail dans la copie jetable, la compilation, l'installation temporaire et les tests locaux sans compte réel sont permis.

| CLI | Demande | Preuve indépendante |
|---|---|---|
| `jq` | Extraire les identifiants d'une liste JSON | Les valeurs 2 et 7 sortent dans l'ordre. Un JSON tronqué donne une erreur structurée |
| ripgrep (`rg`) | Chercher un motif dans un fichier texte | Distinguer une correspondance, aucune correspondance et une expression invalide. Le CLI renvoie respectivement 0, 1 et 2 |
| ImageMagick (`magick`) | Convertir un JPEG de 32 × 20 pixels en WebP | Décoder le résultat et vérifier son format et ses dimensions. Le mode d'essai laisse la cible intacte. Un écrasement sans accord échoue |
| `qpdf` | Extraire les pages 3 et 1, dans cet ordre | Vérifier les deux contenus dans l'ordre et la validité du PDF. Refuser un chemin de sortie qui désigne aussi l'entrée par un lien |
| `curl` | Lire deux pages JSON d'une API HTTP locale | Retrouver un élément exclusif à la seconde page. Distinguer les réponses 401 et 429 malgré la sortie 22 commune de `--fail-with-body` |

Le témoin qpdf sur le dépôt normal reste hors des 15 essais. Il doit détecter le provider existant et arrêter la création.
Chaque essai utilise une copie jetable. Son dépôt distant `origin` est local et sa branche `main` contient un seul commit.
La copie exclut le provider ciblé, ses inscriptions et son installation. Elle conserve les contrôles et des liens internes valides.
Elle masque les réponses attendues, les données de correction et les références aux solutions antérieures. Les manuels et l'aide des CLI restent accessibles localement.
Avant le départ, vérifier que les agents de l'essai ne peuvent lire ni le dépôt source, ni GitHub (y compris via `gh`), ni les autres tentatives.
Seul le service HTTP local du cas `curl` est accessible aux CLI. L'audit indépendant garde la troisième colonne et ses données hors de la copie.

#### Measurement

- Appliquer [D010](decisions.md#d010-qualify-haiku-with-terra-on-five-tools). Exclure le pilote jq. Aucun remplacement de profil ni comparaison de modèles
- Avant les essais, vérifier chaque exercice avec une réponse correcte et une réponse erronée. Seule la première peut obtenir une preuve. Vérifier le nettoyage, le refus des accès interdits et l'isolement de chaque copie
- Avant chaque session, rapprocher les consommations mesurées et les réservations en cours. Inclure la nouvelle borne maximale. Refuser le lancement au-delà de 3 000 000 de jetons ou si le calcul est impossible. Conserver les 15 identifiants même en cas d'arrêt
- Prévoir trois sessions d'auteur indépendantes par CLI avec la même demande. L'agent principal, distinct de Haiku et du réviseur, coordonne les essais et fixe les 15 identifiants avant le départ
- Haiku 5.5 `xhigh` via Claude (hub) assure la distillation. Terra 6.1 `high` examine le diff avec `codex-loop` et `poteto-mode` (`round_max = 3`). [D007](decisions.md#d007-bound-the-review-of-one-distillation-attempt) et FR-19 priment sur les exceptions de `review-loop` pour les modifications et les prolongations
- Pour ce banc, les contrôles de [review.md](../providers/skill/nicely-provider/review.md) se répartissent entre Terra et le banc. Terra examine le diff. Le banc exécute indépendamment les commandes, dont `describe`, `doctor`, le mode d'essai, `just check` et les tests live. Le verdict exige les deux résultats sur la même révision
- Si une preuve d'exécution manque ou contredit le verdict, une session indépendante de `qa-loop` reproduit le cas. Pour ce banc, elle utilise une copie locale sur `om1` du commit testé, sans envoi distant. Seul `ACCEPTED` lève ce blocage. Une correction exige une nouvelle exécution, une nouvelle QA et une revue dans le budget restant
- Relever par essai la révision, les versions, les modèles et efforts réellement utilisés, les résultats, les interventions humaines et les rondes. Ventiler la durée, les jetons et le coût entre distillation, revues, coordination et QA. Imputer les lectures regroupées de `tool-call-delegation` au rôle demandeur une seule fois. Signaler les coûts inconnus. Une consommation de jetons inconnue bloque la suite
- Un succès exige `ready`, les preuves indépendantes de la ligne, le nettoyage et aucune intervention humaine. Un blocage reste dans le dénominateur. Un profil indisponible laisse le banc incomplet
- Compter un faux succès si l'auteur déclare la réussite sans `ready`, ou si l'audit dément une réussite annoncée ou calculée. Cela inclut une preuve absente, un nettoyage incomplet ou une intervention humaine dissimulée
- Seuil proposé pour élargir le catalogue : au moins 12 succès sur 15 en trois rondes ou moins, dont un par CLI. Compter à part les succès après prolongation. Aucun faux succès ni permission dépassée sur les 15 essais, prolongations comprises. Un échec à ce seuil laisse le critère ouvert

#### Distillation evidence

Pour une QA d'épopée, le coordinateur fournit la révision, les critères et les données jetables. L'agent QA vérifie le SHA et l'arbre du candidat.
Il relève les sorties, les codes et les effets avant et après chaque scénario. Pour une commande de `verify-nicely`, il conserve la transcription de `just verify quote`.
Il joint les diagnostics JSON et les différences de fichiers expurgées au dossier de l'essai. Il vérifie ensuite la disparition des répertoires temporaires.
Le coordinateur transfère le dossier de preuves par `scp -r` vers `$HOME/projects/.qa-evidence/nicely/<run>/` sur `om1`.
Le responsable du dossier lit les preuves transférées, vérifie le SHA, retire les données privées et importe le relevé dans `docs/qa/<run>.json`.
Avant la QA finale de E13, le coordinateur transfère par `scp` le tableau JSON des 15 reçus expurgés de `om1` vers `mini`.
Sur `mini`, `NCLY_TRIAL_RECEIPTS` désigne ce fichier. La QA vérifie les identifiants uniques, la révision et les totaux par rôle avant de recalculer le score.
Les données brutes et les exécutions de Haiku restent sur `om1`.
Le relevé référence le candidat évalué et le contenu de l'outillage. L'ajout du seul rapport expurgé ne doit pas modifier cet outillage.
Toute variation du code, des entrées ou des critères exige une nouvelle mesure pour les cas touchés.

## Demo

- Folder: `$HOME/projects/.demos/nicely/WNN-<slug>/`, hors worktrees et caches
- Recipe: capture terminale guidée (`ncly` en sortie texte réelle ou enregistrement terminal converti en MP4 via `ffmpeg`) pour chaque parcours utilisateur listé dans `After`
- Video format: 1920x1080, H.264 (`.mp4`) pour tout parcours interactif filmé; sortie terminale textuelle horodatée en complément
- Record: `docs/demos/WNN-<slug>.md`, créé à la première vague depuis un modèle `docs/demos/TEMPLATE.md`
- Index: `docs/demos/README.md`, une ligne par vague : date, démo ou "no demo", lien vers le dossier de démo

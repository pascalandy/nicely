# NCLY : Décisions du plan

Ce journal consigne les décisions de structure du plan sous `plan/` (espace `D001`, `D002`, distinct des décisions d'architecture de [docs/north-star/decisions/](../docs/north-star/decisions/README.md)).

## D001: Décomposition initiale en deux vagues (W26 et W27) et coexistence avec le backlog

- Date: 2026-12-10
- Trigger: décomposition initiale (Procédure A)
- Decision: Structurer l'initiative en deux vagues, `W26` (`local-logging-foundation`, `active`, `executor: agent`) et `W27` (`outbound-telemetry-worker`, `planned`, `executor: human`), en démarrant la numérotation à `W26` et en faisant coexister `plan/` avec [docs/backlog/](../docs/backlog/README.md).
- Why: Pascal a approuvé explicitement la dérogation à deux vagues (plutôt que 3 à 7 par défaut) après 6 rondes d'alignement et 4 rondes de conseil multi-modèles : `W26` livre une tranche locale complète et immédiatement prête pour les agents sans bloquant humain, tandis que `W27` regroupe la télémétrie sortante et le Worker Cloudflare dépendant des choix humains (domaine Cloudflare, projet PostHog US, secrets `fnox`). La numérotation à `W26` prolonge proprement les livraisons figées M00 à M23 ainsi que M24 et M25. La coexistence avec `docs/backlog/` est entérinée par [D085](../docs/north-star/decisions/D085-logging-and-telemetry.md).
- Affects: `W26` (nouvelle), `W27` (nouvelle), `01-project.md`

## D002: Dérogation au point de maturité CI baseline (RWP_18)

- Date: 2026-12-10
- Trigger: dérogation PM (point de maturité CI baseline)
- Decision: Dispenser `W26` d'une tâche initiale de mise en place CI baseline (`RWP_18`), tout en conservant `Verify: just check` sur chaque tâche agent.
- Why: Le dépôt `pascalandy/nicely` possède déjà [AGENTS.md](../AGENTS.md), un [justfile](../justfile) complet avec `just check` et `just signoff`, et une configuration [lefthook.yml](../lefthook.yml) pré-commit/pré-push. Les prérequis outillage propres à `plan/` (`limits.go`, `docs.go`, `scripts/check.sh`, `D085` et `observability.md`) ont déjà été livrés avant la décomposition initiale. Le point de maturité `RWP_19` reste honoré par la tâche `E04-T04`, qui met à jour la compétence `.agents/skills/verify-nicely/` pour le nouveau domaine `log`.
- Affects: `W26`

## D003: Convergence de la planification active dans plan/, bande W8xx et retrait de D069

- Date: 2026-12-10
- Trigger: décision structurelle du PM
- Decision:
  1. Faire converger toute la planification active depuis [docs/backlog/](../docs/backlog/README.md) vers `plan/` (Rolling Wave Planning) et retirer la règle des jalons GitHub du backlog. `docs/backlog/` conserve l'historique `1xx` livré, les éléments stationnés (`Parked`) et les idées `6xx`, et l'historique figé `M00` à `M23` reste intact.
  2. Migrer les éléments `Ready` non codés [COR-106](../docs/backlog/COR-106-looks-themes.md), [COR-102](../docs/backlog/COR-102-canadian-french.md) et [COR-105](../docs/backlog/COR-105-aur-package.md) en vagues `proposed` `W28` (`looks-and-themes`, `executor: human`), `W29` (`canadian-french`, `executor: agent`) et `W30` (`aur-package`, `executor: human`), et passer leurs fiches `docs/backlog/` à `Parked` en conservant leurs cartes intactes.
  3. Établir la bande de stationnement `W8xx` avec `W801` (`custom-providers`, `proposed`, `executor: agent`, traçant [D083](../docs/north-star/decisions/D083-official-and-custom-providers.md) et [COR-642](../docs/backlog/COR-642-custom-providers.md)) : dérogation approuvée par le PM à la convention d'identifiants de vague à deux chiffres, validée par `plan_graph.py`.
  4. Retirer [D069](../docs/north-star/decisions/D069-recorded-sessions.md) (capture des sessions par notes Git) sans créer de vague `W802`, remplacé par [D073](../docs/north-star/decisions/D073-providers-in-the-repository.md) (providers officiels dans le dépôt) et la QA indépendante de Rolling Wave Planning (`#458`, `#451`, `#478`, `#479` et `#480` fermées comme non planifiées).
- Why: Maintenir deux files actives (`docs/backlog/` et `plan/`) crée une ambiguïté sur la prochaine tâche et oblige à synchroniser des jalons GitHub devenus superflus. Regrouper toutes les vagues futures dans `plan/` laisse un seul point d'entrée (`01-project.md`), conserve l'historique et les références de cartes vérifiées par `just test`, réserve la bande `W8xx` aux chantiers futurs hors séquence immédiate et écarte `D069` devenu obsolète depuis `D073`.
- Affects: `01-project.md`, `W28` (nouvelle), `W29` (nouvelle), `W30` (nouvelle), `W801` (nouvelle), [D085](../docs/north-star/decisions/D085-logging-and-telemetry.md), [D069](../docs/north-star/decisions/D069-recorded-sessions.md)

## D004: Douze langues en trois vagues (W29, W31, W32)

- Date: 2026-12-11
- Trigger: décision structurelle du PM (alignement sur le jeu de douze langues de Mixtape `D131`)
- Decision:
  1. Réviser `W29` (issu de `D003`) de `canadian-french` vers `languages` (`plan/waves/W29-languages.md`, `proposed`, `executor: agent`) pour livrer la base i18n multilingue (`sdk/analysis/catalogtext`, glossaire partagé des termes non traduits, parité des champs de gabarit, vérification CLDR par langue remplaçant `checkOneForm` dans `sdk/i18n/rules.go`, détection des entrées non traduites) et la première traduction complète en français canadien (`fr-CA`, vouvoiement).
  2. Ajouter deux vagues `proposed` (`executor: agent`) après `W30` (`aur-package`) : `W31` (`more-languages`) pour les sept langues latines et cyrilliques (`es`, `pt-BR`, `de`, `it`, `tr`, `id`, `ru`) et `W32` (`cjk-languages`) pour les quatre langues CJK (`zh-Hans`, `zh-Hant`, `ja`, `ko`).
  3. Garder les langues de droite à gauche (`ar`, `he`) hors portée jusqu'à une demande explicite du PM, parce que la mise en page bidirectionnelle en terminal exige une conception distincte.
- Why: Le jeu de douze langues aligne Nicely sur la cible produit de Mixtape (`D131`) en trois vagues ordonnées par risque technique. Faire de `W29` la preuve complète de l'outillage mécanique et du flux de traduction par agent évite de multiplier onze langues avant que `CheckCatalogs` ne valide les pluriels CLDR propres à chaque langue (`one`/`few`/`many`/`other` en russe, `other` seul en japonais, coréen, chinois et indonésien). Placer `W31` et `W32` après `W30` évite de bloquer la publication du paquet AUR tout en conservant `W30` à son identifiant et à son rang sans renumérotation.
- Affects: `01-project.md`, `W29` (révisée), `W31` (nouvelle), `W32` (nouvelle), [D012](../docs/north-star/decisions/D012-translatable-from-day-one.md), [D085](../docs/north-star/decisions/D085-logging-and-telemetry.md), [COR-102](../docs/backlog/COR-102-canadian-french.md)

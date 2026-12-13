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
  2. Migrer les éléments `Ready` non codés [COR-106](../docs/backlog/COR-106-looks-themes.md), [COR-102](../docs/backlog/COR-102-canadian-french.md) et [COR-105](../docs/backlog/COR-105-aur-package.md) en vagues `proposed` `W28` (`looks-and-themes`, `executor: human`), `W29` (`i18n`, `executor: agent`, détaillée en `D004`) et `W30` (`aur-package`, `executor: human`), et passer leurs fiches `docs/backlog/` à `Parked` en conservant leurs cartes intactes.
  3. Établir la bande de stationnement `W8xx` avec `W801` (`custom-providers`, `proposed`, `executor: agent`, traçant [D083](../docs/north-star/decisions/D083-official-and-custom-providers.md) et [COR-642](../docs/backlog/COR-642-custom-providers.md)) : dérogation approuvée par le PM à la convention d'identifiants de vague à deux chiffres, validée par `plan_graph.py`.
  4. Retirer [D069](../docs/north-star/decisions/D069-recorded-sessions.md) (capture des sessions par notes Git) sans créer de vague `W802`, remplacé par [D073](../docs/north-star/decisions/D073-providers-in-the-repository.md) (providers officiels dans le dépôt) et la QA indépendante de Rolling Wave Planning (`#458`, `#451`, `#478`, `#479` et `#480` fermées comme non planifiées).
- Why: Maintenir deux files actives (`docs/backlog/` et `plan/`) crée une ambiguïté sur la prochaine tâche et oblige à synchroniser des jalons GitHub devenus superflus. Regrouper toutes les vagues futures dans `plan/` laisse un seul point d'entrée (`01-project.md`), conserve l'historique et les références de cartes vérifiées par `just test`, réserve la bande `W8xx` aux chantiers futurs hors séquence immédiate et écarte `D069` devenu obsolète depuis `D073`.
- Affects: `01-project.md`, `W28` (nouvelle), `W29` (nouvelle), `W30` (nouvelle), `W801` (nouvelle), [D065](../docs/north-star/decisions/D065-backlog-items.md), [D085](../docs/north-star/decisions/D085-logging-and-telemetry.md), [D069](../docs/north-star/decisions/D069-recorded-sessions.md)

## D004: Douze langues en trois vagues (W29, W31, W32)

- Date: 2026-12-11
- Trigger: demande du PM d'aligner l'internationalisation de Nicely sur le jeu de douze langues retenu dans Mixtape (`D131`) et sur les bonnes pratiques multilingues
- Decision:
  1. Structurer `W29` (`i18n`, `plan/waves/W29-i18n.md`, `proposed`, `executor: agent`) pour livrer la base i18n multilingue (`sdk/analysis/catalogtext`, glossaire partagé des termes non traduits, parité des champs de gabarit sur l'union des formes de pluriel, vérification CLDR par langue dans `sdk/i18n/rules.go` et [sdk.md](../docs/north-star/contract/sdk.md), détection des entrées non traduites, politique de confirmation multilingue dans [modes.md](../docs/north-star/contract/modes.md) et [D059](../docs/north-star/decisions/D059-no-buttons.md) acceptant toujours ASCII `y`/`yes`) et la première traduction complète en français canadien (`fr-CA`, vouvoiement).
  2. Fixer la règle CLDR de `CheckCatalogs` pour `go-i18n` v2 : `other` seul pour `id`, `zh-Hans`, `zh-Hant`, `ja` et `ko` ; `one` et `other` pour `en`, `fr-CA`, `es`, `pt-BR`, `de`, `it` et `tr` (en acceptant l'omission de la forme romane `many` des multiples exacts du million, couverte par le repli vers `other` de `go-i18n`) ; `one`, `few`, `many` et `other` pour `ru`.
  3. Ajouter deux vagues `proposed` (`executor: agent`) après `W30` (`aur-package`) : `W31` (`more-languages`) pour les sept langues latines et cyrilliques (`es`, `pt-BR`, `de`, `it`, `tr`, `id`, `ru`) et `W32` (`cjk-languages`) pour les quatre langues CJK (`zh-Hans`, `zh-Hant`, `ja`, `ko`).
  4. Garder les langues de droite à gauche (`ar`, `he`) hors portée jusqu'à une demande du PM. La revue de ton `fr-CA` par Pascal reste un UAT PM après `W29` (sans tâche UAT dans le plan, selon `RWP_01`), tandis que `W31` et `W32` reposent sur la suite mécanique sans relecture humaine.
- Why: Le jeu de douze langues et les trois vagues suivent la décision déjà arrêtée par le PM dans Mixtape (`D131`) tout en tenant compte des spécificités CLI Go (`go-i18n` v2, CLDR, confirmations ASCII sans IME, largeur double CJK). Placer `W31` et `W32` après `W30` laisse `W29` prouver la base mécanique et le glossaire avant d'ajouter onze catalogues, sans retarder le paquet AUR.
- Affects: `01-project.md`, `W29`, `W31` (nouvelle), `W32` (nouvelle), [COR-102](../docs/backlog/COR-102-canadian-french.md), [D012](../docs/north-star/decisions/D012-translatable-from-day-one.md), [D085](../docs/north-star/decisions/D085-logging-and-telemetry.md)

## D005: Affected checks for subtasks, full proof for epic closure

- Date: 2026-12-11
- Trigger: PM request to reduce ordinary PR check time
- Decision: Make `just check` select affected packages, with conservative full fallback. Keep `just check-full` exhaustive
- Why: Subtasks need relevant feedback. Epic closure and releases need every verification suite
- Closure: Follow [verification.md](../docs/north-star/rules/verification.md#close-an-epic)
- Affects: `justfile`, hooks, CI, releases, and epic closure

## D006: Insert W27B before expanding the provider catalog

- Date: 2026-12-12
- Trigger: Le PM demande une vague dédiée aux contrôles exécutables de distillation
- Decision: Insérer [W27B](waves/W27B-provider-distillation.md) après W27, au premier rang disponible des vagues proposées. Conserver W26 active et W27 planifiée. Revoir cette priorité au bilan de W26 si W27 attend encore ses prérequis humains
- Why: Sur `9d7817a0`, retirer `tuning-password-file` de la vague qpdf en mémoire a changé le résultat de 67 sur 67 à 66 sur 66. La [requête de fin](../providers/skill/nicely-provider/review/jobs.md#the-wave) a accepté les deux résultats pour la même demande `Jobs: all`
- Affects: [Ordre des vagues](01-project.md#waves), [COR-635](../docs/backlog/COR-635-progress-validator.md) et la partie de [COR-636](../docs/backlog/COR-636-upstream-scan.md) qui compare les versions sur demande. La surveillance périodique reste hors portée

## D007: Bound the review of one distillation attempt

- Date: 2026-12-12
- Trigger: Le PM fixe un budget normal de trois revues et réserve deux prolongations à l'agent principal
- Decision: Chaque ronde a un nouveau réviseur indépendant de l'auteur. La première couvre toute la demande. Les suivantes couvrent les constats ouverts, les corrections et leurs effets. Une revue propre de la révision courante termine le cycle dès la première ronde possible
- Decision: Après trois rondes, la tentative s'arrête avec ses constats, sauf autorisation motivée de l'agent principal pour la quatrième. La cinquième exige sa propre autorisation. Une reprise conserve le compteur. Après cinq rondes, tout constat bloquant ou correctif non revu empêche le verdict `ready`
- Why: L'auteur de la [tentative qpdf](https://github.com/pascalandy/nicely/pull/579) a corrigé six constats après la troisième revue sans nouvelle vérification. La [distillation de FFmpeg](https://github.com/pascalandy/nicely/pull/614) a obtenu un verdict favorable à la cinquième
- Affects: Le verdict des providers officiels dans [W27B](waves/W27B-provider-distillation.md). Le [banc d'essai](qa.md#provider-distillation) mesure séparément le succès dans le budget normal. La QA indépendante des épopées garde ses propres règles

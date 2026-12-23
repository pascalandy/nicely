# NCLY : Décisions du plan

Ce journal consigne les décisions de structure du plan sous `plan/` (espace `D001`, `D002`, distinct des décisions d'architecture de [docs/north-star/decisions/](../docs/north-star/decisions/README.md)).

## D001: Décomposition initiale en deux vagues (W26 et W27) et coexistence avec le backlog

- Date: 2026-12-10
- Trigger: décomposition initiale (Procédure A)
- Decision: Structurer l'initiative en deux vagues, `W26` (`local-logging-foundation`, `active`, `executor: agent`) et `W27` (`outbound-telemetry-worker`, `planned`, `executor: human`), en démarrant la numérotation à `W26` et en faisant coexister `plan/` avec [docs/backlog/](../docs/ideas.md).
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
  1. Faire converger toute la planification active depuis [docs/backlog/](../docs/ideas.md) vers `plan/` (Rolling Wave Planning) et retirer la règle des jalons GitHub du backlog. `docs/backlog/` conserve l'historique `1xx` livré, les éléments stationnés (`Parked`) et les idées `6xx`, et l'historique figé `M00` à `M23` reste intact.
  2. Migrer les éléments `Ready` non codés [COR-106](waves/W28-looks-and-themes.md), [COR-102](waves/W29-i18n.md) et [COR-105](waves/W30-aur-package.md) en vagues `proposed` `W28` (`looks-and-themes`, `executor: human`), `W29` (`i18n`, `executor: agent`, détaillée en `D004`) et `W30` (`aur-package`, `executor: human`), et passer leurs fiches `docs/backlog/` à `Parked` en conservant leurs cartes intactes.
  3. Établir la bande de stationnement `W8xx` avec `W801` (`custom-providers`, `proposed`, `executor: agent`, traçant [D083](../docs/north-star/decisions/D083-official-and-custom-providers.md) et [COR-642](waves/W801-custom-providers.md)) : dérogation approuvée par le PM à la convention d'identifiants de vague à deux chiffres, validée par `plan_graph.py`.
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
- Affects: `01-project.md`, `W29`, `W31` (nouvelle), `W32` (nouvelle), [COR-102](waves/W29-i18n.md), [D012](../docs/north-star/decisions/D012-translatable-from-day-one.md), [D085](../docs/north-star/decisions/D085-logging-and-telemetry.md)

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
- Why: Sur `9d7817a0`, retirer `tuning-password-file` de la vague qpdf en mémoire a changé le résultat de 67 sur 67 à 66 sur 66. La [requête de fin](../.agents/skills/distill-a-provider/review/jobs.md#the-wave) a accepté les deux résultats pour la même demande `Jobs: all`
- Affects: [Ordre des vagues](01-project.md#waves), [COR-635](../docs/ideas.md#core-ideas) et la partie de [COR-636](../docs/ideas.md#core-ideas) qui compare les versions sur demande. La surveillance périodique reste hors portée

## D007: Bound the review of one distillation attempt

- Date: 2026-12-12
- Trigger: Le PM fixe un budget normal de trois revues et réserve deux prolongations à l'agent principal
- Decision:
  1. Un nouveau réviseur indépendant de l'auteur couvre toute la demande à la première ronde. Chaque ronde suivante confie les constats ouverts, les corrections et leurs effets à un nouveau réviseur indépendant
  2. Dès la première approbation de la révision courante, la revue peut se terminer. À chaque ronde, un `blocker` ou un `should` ouvert, un [signalement](../.agents/skills/distill-a-provider/review.md) sans justification ou une modification non revue, même rédactionnelle, interdit `ready`
  3. L'agent principal coordonne la tentative sans écrire ni réviser le provider. Après trois rondes, lui seul peut autoriser la quatrième, puis la cinquième, chacune par décision motivée. Il faut un constat documenté à résoudre ou une correction à revérifier. Une reprise conserve le compteur. Aucune sixième ronde
- Why: L'auteur de la [tentative qpdf](https://github.com/pascalandy/nicely/pull/579) a corrigé six constats après la troisième revue sans nouvelle vérification. La [distillation de FFmpeg](https://github.com/pascalandy/nicely/pull/614) a obtenu un verdict favorable à la cinquième
- Affects: Le verdict des providers officiels dans [W27B](waves/W27B-provider-distillation.md). Le [banc d'essai](qa.md#provider-distillation) mesure séparément le succès dans le budget normal. La QA indépendante des épopées garde ses propres règles

## D008: Prioritize W27B and pause W26

- Date: 2026-12-12
- Trigger: Pascal demande le statut actif pour la distillation et autorise la suspension de W26 en conservant ses tâches, puis W27
- Decision:
  1. Par dérogation aux transitions ordinaires, placer W27B en tête comme seule vague active, W26 en `planned` et W27 en `proposed`. Les identifiants restent fixes. Cet ordre remplace celui de D006
  2. Conserver les [briefs W26](suspended/W26-local-logging-foundation.md), leur [graphe](suspended/W26-local-logging-foundation.graph.json) et les [épopées W27](suspended/W27-outbound-telemetry-worker.md) à l'identique de `9d7817a0`. Ces instantanés historiques sont hors du répertoire des vagues exécutables
  3. Garder ouvertes les 26 issues W26 et les quatre épopées W27. Poser `0-impediment` sur les 22 tâches W26, QA et démo comprises. Cette suspension préserve les liens, les affectations et les résultats. Aucun de ces 22 éléments ne portait ce blocage au départ
  4. Au bilan de W27B, rapprocher les instantanés de GitHub. Restaurer les briefs W26 et les épopées W27 avec leurs numéros. Réévaluer les dépendances, les vérifications et les nouvelles exigences de QA avant de régénérer le graphe. Après accord du PM, retirer uniquement les blocages de cette suspension encore sans autre motif. Vérifier les tâches prêtes avant la reprise
- Why: Une seule vague reste exécutable. Aucune livraison, démo ou QA des vagues déplacées n'est présumée terminée
- Affects: [Projet](01-project.md#waves), W27B, W26, W27 et [QA](qa.md#provider-distillation). Le dossier d'affaires de W26 et W27 reste inchangé

## D009: Split live verification

- Date: 2026-12-14
- Trigger: Le brouillon de [E11-T03](https://github.com/pascalandy/nicely/issues/652) modifie 1 705 lignes avec les tests
- Decision: E11-T06 valide les actions et les sources. E11-T07 vérifie les événements et les preuves. E11-T03 conserve la commande et son essai réel avec qpdf
- Why: Chaque partie peut échouer séparément. Les contrôles hors ligne peuvent précéder l'exécution locale
- Affects: [W27B](waves/W27B-provider-distillation.md), les deux QA de E11 et la démo. Les autorisations, les scénarios et les critères de réussite restent identiques

## D010: Qualify Haiku with Terra on five tools

- Date: 2026-12-14
- Trigger: Pascal confirme le duo du pilote jq pour les 15 essais officiels. Le vérificateur actuel ne couvre que deux lectures qpdf
- Decision:
  1. Confier les 15 distillations à Haiku 5.5 `xhigh` via Claude (hub) et les revues à Terra 6.1 `high`. Garder [D007](#d007-bound-the-review-of-one-distillation-attempt). Exclure le pilote jq et toute comparaison de modèles
  2. Avant de figer la campagne, livrer séparément les adaptations du vérificateur demandées par Pascal. Prouver les cinq exercices et leurs refus dans des environnements isolés. Conserver les mêmes critères de preuve, de nettoyage et de revue pour `ready`
  3. Avant toute session, réserver son maximum dans le plafond commun de 3 000 000 de jetons. Arrêter si la consommation ou la borne ne peut être vérifiée. Compter les entrées et sorties de la distillation, des revues, de la coordination et de la QA
- Why: Les deux lectures qpdf ne permettent de valider aucun des cinq exercices. Des essais prématurés mesureraient cette limite du vérificateur
- Affects: [Mesure](qa.md#measurement), [qualification](waves/W27B-provider-distillation.md#epics) et QA finale de E13. Les résultats antérieurs restent distincts

## D011: Close W27B and pivot to SDK plumbing and three-verb distillation

- Date: 2026-12-22
- Trigger: Le reality check et les essais sur `gzip` montrent que la plomberie Go répétée dans chaque provider (`8 079` lignes sur les sept providers) et la fragmentation du skill bloquent l'autonomie bien avant les modèles
- Decision:
  1. Clore [W27B](waves/W27B-provider-distillation.md) sur son acquis livré et accepté en QA : épopées `E09` (`#629`), `E10` (`#630`) et `E11` (`#631`), ainsi que `E12-T01` à `E12-T07` (`#666`) et `E13-T01` à `E13-T04` + `E13-QA1`
  2. Retirer [D010](#d010-qualify-haiku-with-terra-on-five-tools) et le banc synthétique de 15 essais Haiku/Terra (`E13-T05` `#669`, `E13-QA2` `#670`, épopée `E13` `#633`). Remplacer `E12-T08` (`#667`), `E12-QA2` (`#668`), `E12` (`#632`) et `W27B-DEMO` (`#671`) par la refonte suivante
  3. Enchaîner directement sur trois livrables ciblés avant de réactiver `W26` (`ncly log`) : (a) absorber la plomberie répétée dans `sdk/wrap`, `sdk/platform` et `sdk/providertest`, (b) simplifier `tools/cmd/distill` en trois verbes techniques (`start`, `status`, `verify`, avec `--offline`, `--jobs all` par défaut, sans `--request` ni `review`/D007) et réunir le skill dans `.agents/skills/distill-a-provider/`, (c) basculer `nicely-research` en couche d'observation optionnelle sur des distillations conservées menant à des PR officielles
- Why: Brûler jusqu'à 3 000 000 de jetons sur 15 essais synthétiques avec l'ancien SDK mesurerait une architecture déjà condamnée. Les règles de workflow et de revue (`--request`, compteur de rondes D007) relèvent de l'utilisateur, pas de Nicely
- Affects: [Projet](01-project.md#waves), [W27B](waves/W27B-provider-distillation.md), [D007](#d007-bound-the-review-of-one-distillation-attempt), [D010](#d010-qualify-haiku-with-terra-on-five-tools) et `W26` (qui reste suspendue le temps de la refonte)

## D012: Deliver the twelve languages before W26, W27, W28 and W30

- Date: 2026-12-23
- Trigger: Pascal demande de livrer l'internationalisation maintenant et approuve les critères AC-01 à AC-12
- Decision:
  1. Placer `W29`, `W31` et `W32`, dans cet ordre, avant `W26`, `W27`, `W28` et `W30`. Cet ordre remplace celui de [D004](#d004-douze-langues-en-trois-vagues-w29-w31-w32), qui plaçait `W31` et `W32` après `W30`, et la priorité à `W26` du point 3 de [D011](#d011-close-w27b-and-pivot-to-sdk-plumbing-and-three-verb-distillation). Il remplace aussi l'ordre entre apparences et français du point 6 de [D080](../docs/north-star/decisions/D080-looks-and-themes.md). Le contenu de `W26` et `W27` reste inchangé
  2. Livrer les trois vagues dans une seule pile de six PR : plan, règles et chargement des catalogues, texte visible, `fr-CA`, sept langues de `W31`, quatre langues de `W32`
     - Le compte de douze langues prend le chinois pour une seule langue. Avec ses deux écritures, la pile livre 12 traductions : `fr-CA`, les sept de `W31` et les quatre de `W32`. Avec `en`, chaque propriétaire a donc 13 catalogues
  3. Une traduction fausse bloque chaque PR : clé en trop, champ de gabarit manquant ou inconnu, forme de pluriel absente ou étrangère à la langue, valeur laissée en anglais hors exceptions. L'omission de la forme romane `many` reste admise, comme au point 2 de D004. Une langue absente ou une clé non traduite retombe sur l'anglais. Ces deux cas et une traduction périmée, qui reste affichée, bloquent seulement une release, parce que de nouveaux providers arrivent sur `main` chaque jour
  4. Garder les descriptions pour traducteurs dans `en.toml` seulement. Chaque traduction porte dans `hash` l'empreinte du texte anglais qu'elle traduit, ce qui révèle une traduction périmée
  5. Limiter le repli à une même langue et à une même écriture : `fr` et `fr-FR` donnent `fr-CA`, `pt-PT` donne `pt-BR`, `es-MX` donne `es`. `eu`, `gl`, `be`, `kk`, `az` et `ms` donnent l'anglais, même si `golang.org/x/text` les rapproche d'une autre langue
  6. Garantir `y` et `yes` une seule fois, dans `sdk/tui/confirm.go`, pour toutes les langues
  7. Écrire les titres en capitales dans chaque catalogue, `en` compris. Aucun code ne change la casse d'un texte traduit
  8. Exempter de la règle du texte en dur `sdk/providerrepo`, outil de mainteneur, et le journal de débogage de complétion de Cobra. Ce point retire `sdk/providerrepo/` et `internal/cli/values.go` des chaînes à migrer selon `W29`
  9. Garder le mot « provider » en français jusqu'à nouvel ordre du PM
  10. Faire relire chaque langue par un agent qui ne l'a pas traduite, contre le glossaire versionné. Ce point remplace l'absence de relecture prévue par D004 pour `W31` et `W32`
- Why: Pascal veut les douze langues dès maintenant. Les trois vagues partagent les mêmes règles et le même glossaire, donc une seule pile évite de refaire ces bases
- Affects: [Projet](01-project.md#waves), [W29](waves/W29-i18n.md), [W31](waves/W31-more-languages.md), [W32](waves/W32-cjk-languages.md), [D004](#d004-douze-langues-en-trois-vagues-w29-w31-w32), [D011](#d011-close-w27b-and-pivot-to-sdk-plumbing-and-three-verb-distillation), [D080](../docs/north-star/decisions/D080-looks-and-themes.md)

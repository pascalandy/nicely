---
id: W31
project: NCLY
status: planned
label: wave:W31
skill_version: "4.5.0"
executor: agent
---

# W31: more-languages

## Goal

Livrer les sept langues à écriture latine ou cyrillique du jeu de douze langues (`es`, `pt-BR`, `de`, `it`, `tr`, `id`, `ru`) dans core, le SDK et les providers officiels livrés sur la base i18n de `W29`.

## Exit criteria

Les identifiants `AC` sont ceux que le PM a approuvés avec [D012](../decisions.md#d012-deliver-the-twelve-languages-before-w26-w27-w28-and-w30). Les règles de `W29` s'appliquent aux sept langues.

- [ ] **AC-05** Core, le SDK et chaque provider officiel présent sur `main` au dernier rebase sont entièrement traduits en `es`, `pt-BR`, `de`, `it`, `tr`, `id` et `ru`
- [ ] **AC-06, AC-07, AC-09** La sélection de la langue, les confirmations et l'invariance de `--json` tiennent pour chacune des sept langues
- [ ] **AC-08** Un message nommé affiche trois formes distinctes en russe pour 1, 2 et 5
- [ ] **AC-10** Les colonnes de l'aide, de `doctor` et des tableaux ont la même largeur d'affichage en `de` et `ru`, et les titres turcs montrent le bon `İ`. Des tests le prouvent sur `om1` et sur le Mini, avec une capture de chacun
- [ ] **AC-11** Pour chaque langue, un agent qui ne l'a pas traduite donne un verdict écrit sans constat ouvert, contre le glossaire versionné
- [ ] **AC-12** La PR est prête à fusionner : signoff et CI verts, vérification et revue indépendantes, README et contrat à jour

## Scope

- Trace [D012](../../docs/north-star/decisions/D012-translatable-from-day-one.md) et [D004](../decisions.md) sur la base mécanique, le glossaire, la politique de confirmation et la méthode établis par [W29](W29-i18n.md)
- Un fichier `<tag>.toml` par langue pour `es`, `pt-BR`, `de`, `it`, `tr`, `id` et `ru`, découpable en parallèle à raison d'une tâche par langue dans core, `sdk/` et les providers officiels livrés
- Validation mécanique et relecture par un agent indépendant, sans relecture humaine : formes CLDR par langue (`one`/`few`/`many`/`other` en `ru`, `other` seul en `id`, repli `many`→`other` admis pour `es`/`it`/`pt-BR`), parité des champs `text/template` sur l'union des formes et détection des valeurs non traduites
- Casse turque gérée dans la source du catalogue (`İ`/`I`, aucun `strings.ToUpper` en code sur des titres traduits) et vérification du retour à la ligne et de l'alignement des colonnes pour les libellés longs en allemand et en russe
- Confirmation multilingue alignée sur `W29` (repli ASCII `y`/`yes` toujours accepté), sélection déterministe par `LANG` / `NCLY_LANG`, scénarios d'invariance des champs machine JSON et mise à jour de `README.md`

## Epics

### E15: Deliver the seven Latin and Cyrillic languages

- Traces: [D012](../decisions.md#d012-deliver-the-twelve-languages-before-w26-w27-w28-and-w30), AC-05 à AC-12
- Executor: agent
- Problem (CMO): After `W29`, `ncly` speaks English and Canadian French only.
- Outcome (FMO): Core, the SDK, and every official provider speak the seven languages, with correct plurals, headings, and columns.

#### E15-T01: Translate the seven languages

- Kind: feature · Executor: agent · State: todo · Blocked by: E14-T05
- After: Each catalog folder holds a complete file for `es`, `pt-BR`, `de`, `it`, `tr`, `id`, and `ru`. One agent translates one language.
- Traces: AC-05, AC-08
- Verify: The release check for the seven languages.

#### E15-T02: Prove plurals, headings, and column widths

- Kind: test · Executor: agent · State: todo · Blocked by: E15-T01
- After: Tests cover the Russian forms, the Turkish `İ`, and the columns in German and Russian, on Linux and macOS. One capture comes from each machine.
- Traces: AC-06, AC-07, AC-08, AC-09, AC-10
- Verify: The language tests and the capture on `om1` and on the Mini.

#### E15-T03: Review each language independently

- Kind: chore · Executor: agent · State: todo · Blocked by: E15-T01
- After: Each language has a written verdict without an open finding.
- Traces: AC-11
- Verify: The seven verdicts in the PR.

#### E15-T04: Prove, review, and sign off the pull requests

- Kind: chore · Executor: agent · State: todo · Blocked by: E15-T02, E15-T03
- After: Each PR of the wave has a green signoff and CI, an independent verification, and an independent review. `README.md` and the contract match the delivered behavior.
- Traces: AC-12
- Verify: `just signoff-layers` for the stack, and the evidence quoted in each PR.

---
id: W32
project: NCLY
status: planned
label: wave:W32
skill_version: "4.5.0"
executor: agent
---

# W32: cjk-languages

## Goal

Livrer les quatre langues CJK du jeu de douze langues (`zh-Hans`, `zh-Hant`, `ja`, `ko`) dans core, le SDK et les providers officiels livrés sur la base i18n de `W29`, avec rendu terminal double largeur vérifié.

## Exit criteria

Les identifiants `AC` sont ceux que le PM a approuvés avec [D012](../decisions.md#d012-deliver-the-twelve-languages-before-w26-w27-w28-and-w30). Les règles de `W29` s'appliquent aux quatre langues.

- [ ] **AC-02, AC-05** Core, le SDK et chaque provider officiel présent sur `main` au dernier rebase sont entièrement traduits en `zh-Hans`, `zh-Hant`, `ja` et `ko`. Le contrôle de release exige alors les 12 traductions de D012
- [ ] **AC-06** `zh_TW` et `zh_HK` donnent le chinois traditionnel, `zh_CN` et `zh_SG` le chinois simplifié
- [ ] **AC-07, AC-09** Les confirmations acceptent `y` et `yes` sans méthode de saisie, et `--json` reste invariant dans les 13 catalogues et en `en-XA`
- [ ] **AC-10** Les colonnes de l'aide, de `doctor` et des tableaux ont la même largeur d'affichage en `ja`, `ko` et chinois. Des tests le prouvent sur `om1` et sur le Mini, avec une capture de chacun
- [ ] **AC-11** Pour chaque langue, un agent qui ne l'a pas traduite donne un verdict écrit sans constat ouvert, contre le glossaire versionné
- [ ] **AC-12** La PR est prête à fusionner : signoff et CI verts, vérification et revue indépendantes, README et contrat à jour

## Scope

- Trace [D012](../../docs/north-star/decisions/D012-translatable-from-day-one.md) et [D004](../decisions.md) sur la base mécanique, le glossaire, la politique de confirmation et la méthode établis par [W29](W29-i18n.md)
- Un fichier de catalogue par langue (`zh-Hans.toml`, `zh-Hant.toml`, `ja.toml`, `ko.toml`), exécutable en parallèle à raison d'une tâche par langue dans core, `sdk/` et les providers officiels livrés
- Validation mécanique `CheckCatalogs` pour les règles CLDR `other` seules, la parité des champs `text/template` et l'absence de valeurs laissées en anglais hors glossaire et exceptions
- Vérification du rendu terminal double largeur (`sdk/tui`, Lip Gloss, largeur d'affichage est-asiatique et coupure sans espaces) sur `om1` et `mini`, sélection distincte `zh_CN`/`zh_SG` vers `zh-Hans` et `zh_TW`/`zh_HK` vers `zh-Hant`, confirmations alignées sur `W29` (ASCII `y`/`yes` toujours accepté) et invariance des champs machine JSON
- Hors portée explicite : langues de droite à gauche (`ar`, `he`), reportées jusqu'à une demande du PM parce que la mise en page bidirectionnelle en terminal exige une conception distincte

## Epics

### E16: Deliver the four CJK languages

- Traces: [D012](../decisions.md#d012-deliver-the-twelve-languages-before-w26-w27-w28-and-w30), AC-02, AC-05 à AC-07, AC-09 à AC-12
- Executor: agent
- Problem (CMO): Chinese, Japanese, and Korean readers get English, and no test covers glyphs that take two columns.
- Outcome (FMO): Core, the SDK, and every official provider speak the four languages, with aligned columns.

#### E16-T01: Translate the four languages

- Kind: feature · Executor: agent · State: todo · Blocked by: E15-T01
- After: Each catalog folder holds a complete file for `zh-Hans`, `zh-Hant`, `ja`, and `ko`. One agent translates one language.
- Traces: AC-02, AC-05
- Verify: The release check for the 12 translations.

#### E16-T02: Prove script selection and double-width columns

- Kind: test · Executor: agent · State: todo · Blocked by: E16-T01
- After: Tests cover the four Chinese regions and the columns of help, `doctor`, and tables, on Linux and macOS. One capture comes from each machine.
- Traces: AC-06, AC-07, AC-09, AC-10
- Verify: The language tests and the capture on `om1` and on the Mini.

#### E16-T03: Review each language independently

- Kind: chore · Executor: agent · State: todo · Blocked by: E16-T01
- After: Each language has a written verdict without an open finding.
- Traces: AC-11
- Verify: The four verdicts in the PR.

#### E16-T04: Prove, review, and sign off the pull requests

- Kind: chore · Executor: agent · State: todo · Blocked by: E16-T02, E16-T03
- After: Each PR of the wave has a green signoff and CI, an independent verification, and an independent review. `README.md` and the contract match the delivered behavior.
- Traces: AC-12
- Verify: `just signoff-layers` for the stack, and the evidence quoted in each PR.

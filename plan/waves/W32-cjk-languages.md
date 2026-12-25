---
id: W32
project: NCLY
status: dropped
label: wave:W32
skill_version: "4.5.0"
executor: agent
---

# W32: cjk-languages

Abandonnée le 2026-12-24 par [D012](../decisions.md#d012-translate-the-docs-and-keep-the-cli-in-english) : `ncly` reste en anglais.

## Goal

Livrer les quatre langues CJK du jeu de douze langues (`zh-Hans`, `zh-Hant`, `ja`, `ko`) dans core, le SDK et les providers officiels livrés sur la base i18n de `W29`, avec rendu terminal double largeur vérifié.

## Exit criteria

- [ ] Core, `sdk/` et chaque provider officiel livré disposent d'un catalogue complet pour `zh-Hans`, `zh-Hant`, `ja` et `ko` (`zh-Hans.toml`, `zh-Hant.toml`, `ja.toml`, `ko.toml`), traduit par agent avec le glossaire de `W29`
- [ ] La suite mécanique `CheckCatalogs` de `W29` passe pour les quatre langues, incluant les règles de pluriel CLDR `other` seules, la parité des champs de gabarit et la détection des valeurs non traduites
- [ ] Le retour à la ligne sans espaces et l'alignement des glyphes double largeur (`sdk/tui`, Lip Gloss et largeur d'affichage est-asiatique) sont vérifiés dans l'aide, `doctor`, les tableaux et les erreurs sur Linux (`om1`) et macOS (`mini`)
- [ ] La négociation distingue `zh-Hans` et `zh-Hant` (`zh_CN` et `zh_SG` vers `zh-Hans`, `zh_TW` et `zh_HK` vers `zh-Hant`), la politique de confirmation de `W29` (ASCII `y`/`yes` toujours accepté sans exiger d'IME) fonctionne, et les champs machine JSON restent invariants (codes de sortie, `ok`, `contract_version`, codes d'erreur et d'avertissement, `next`, nombres, énumérations et identifiants, tandis que `message` reste traduit selon [output.md](../../docs/reference/contract/output.md))

## Scope

- Trace [D012](../../docs/explanation/decisions/D012-translatable-from-day-one.md) et [D004](../decisions.md) sur la base mécanique, le glossaire, la politique de confirmation et la méthode établis par [W29](W29-i18n.md)
- Un fichier de catalogue par langue (`zh-Hans.toml`, `zh-Hant.toml`, `ja.toml`, `ko.toml`), exécutable en parallèle à raison d'une tâche par langue dans core, `sdk/` et les providers officiels livrés
- Validation mécanique `CheckCatalogs` pour les règles CLDR `other` seules, la parité des champs `text/template` et l'absence de valeurs laissées en anglais hors glossaire et exceptions
- Vérification du rendu terminal double largeur (`sdk/tui`, Lip Gloss, largeur d'affichage est-asiatique et coupure sans espaces) sur `om1` et `mini`, sélection distincte `zh_CN`/`zh_SG` vers `zh-Hans` et `zh_TW`/`zh_HK` vers `zh-Hant`, confirmations alignées sur `W29` (ASCII `y`/`yes` toujours accepté) et invariance des champs machine JSON
- Hors portée explicite : langues de droite à gauche (`ar`, `he`), reportées jusqu'à une demande du PM parce que la mise en page bidirectionnelle en terminal exige une conception distincte

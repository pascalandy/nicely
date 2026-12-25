---
id: W31
project: NCLY
status: dropped
label: wave:W31
skill_version: "4.5.0"
executor: agent
---

# W31: more-languages

Abandonnée le 2026-12-24 par [D012](../decisions.md#d012-translate-the-docs-and-keep-the-cli-in-english) : `ncly` reste en anglais.

## Goal

Livrer les sept langues à écriture latine ou cyrillique du jeu de douze langues (`es`, `pt-BR`, `de`, `it`, `tr`, `id`, `ru`) dans core, le SDK et les providers officiels livrés sur la base i18n de `W29`.

## Exit criteria

- [ ] Core, `sdk/` et chaque provider officiel livré disposent d'un catalogue complet pour `es`, `pt-BR`, `de`, `it`, `tr`, `id` et `ru` (un fichier `<tag>.toml` par langue), traduit par agent avec le glossaire de `W29` sans relecture humaine
- [ ] La suite mécanique `CheckCatalogs` de `W29` passe pour les sept langues, incluant les formes CLDR par langue (`one`/`few`/`many`/`other` en `ru`, `other` seul en `id`, et `one`+`other` pour `es`, `pt-BR`, `de`, `it`, `tr` avec repli `many`→`other` admis dans `go-i18n`), la parité des champs de gabarit et l'absence de valeurs laissées en anglais hors exceptions
- [ ] La casse turque est écrite directement dans `tr.toml` (`İ`/`I`, sans `strings.ToUpper` sur des titres traduits en code), et les libellés longs en allemand et en russe s'affichent sans troncature ni bris de colonnes dans l'aide, `doctor` et les tableaux
- [ ] La sélection `LANG` / `NCLY_LANG` et la politique de confirmation de `W29` (ASCII `y`/`yes` toujours accepté aux côtés des réponses locales) fonctionnent pour chaque langue, et les champs machine JSON restent invariants sur les sept langues (codes de sortie, `ok`, `contract_version`, codes d'erreur et d'avertissement, `next`, nombres, énumérations et identifiants, tandis que `message` reste traduit selon [output.md](../../docs/reference/contract/output.md))

## Scope

- Trace [D012](../../docs/explanation/decisions/D012-translatable-from-day-one.md) et [D004](../decisions.md) sur la base mécanique, le glossaire, la politique de confirmation et la méthode établis par [W29](W29-i18n.md)
- Un fichier `<tag>.toml` par langue pour `es`, `pt-BR`, `de`, `it`, `tr`, `id` et `ru`, découpable en parallèle à raison d'une tâche par langue dans core, `sdk/` et les providers officiels livrés
- Validation mécanique sans relecture humaine : formes CLDR par langue (`one`/`few`/`many`/`other` en `ru`, `other` seul en `id`, repli `many`→`other` admis pour `es`/`it`/`pt-BR`), parité des champs `text/template` sur l'union des formes et détection des valeurs non traduites
- Casse turque gérée dans la source du catalogue (`İ`/`I`, aucun `strings.ToUpper` en code sur des titres traduits) et vérification du retour à la ligne et de l'alignement des colonnes pour les libellés longs en allemand et en russe
- Confirmation multilingue alignée sur `W29` (repli ASCII `y`/`yes` toujours accepté), sélection déterministe par `LANG` / `NCLY_LANG`, scénarios d'invariance des champs machine JSON et mise à jour de `README.md`

---
id: W31
project: NCLY
status: proposed
label: wave:W31
skill_version: "4.5.0"
executor: agent
---

# W31: more-languages

## Goal

Livrer les sept langues à écriture latine ou cyrillique du jeu de douze langues (`es`, `pt-BR`, `de`, `it`, `tr`, `id`, `ru`) dans core, le SDK et les providers officiels livrés sur la base i18n de `W29`.

## Exit criteria

- [ ] Core, `sdk/` et chaque provider officiel livré disposent d'un catalogue complet pour `es`, `pt-BR`, `de`, `it`, `tr`, `id` et `ru` (un fichier `<tag>.toml` par langue), traduit par agent avec le glossaire de `W29` sans relecture humaine
- [ ] La suite mécanique `CheckCatalogs` de `W29` passe pour les sept langues, incluant les formes de pluriel CLDR par langue (`one`/`few`/`many`/`other` en `ru`, `other` seul en `id`), la parité des champs de gabarit et l'absence de valeurs laissées en anglais hors exceptions
- [ ] La casse turque est écrite directement dans `tr.toml` (`İ`/`I`, sans `strings.ToUpper` sur des titres traduits en code), et les libellés longs en allemand et en russe s'affichent sans troncature ni bris de colonnes dans l'aide, `doctor` et les tableaux
- [ ] La sélection `LANG` / `NCLY_LANG` et les invites de confirmation localisées fonctionnent pour chaque langue, et le contrat machine JSON reste identique octet pour octet sur les sept langues

## Scope

- Trace [D012](../../docs/north-star/decisions/D012-translatable-from-day-one.md) et [D004](../decisions.md) sur la base mécanique, le glossaire et la méthode établis par [W29](W29-languages.md)
- Un fichier `<tag>.toml` par langue pour `es`, `pt-BR`, `de`, `it`, `tr`, `id` et `ru`, découpable en parallèle à raison d'une tâche par langue dans core, `sdk/` et les providers officiels livrés
- Validation mécanique sans relecture humaine : formes de pluriel CLDR propres à chaque langue (`one`/`few`/`many`/`other` en `ru`, `other` seul en `id`), parité des champs `text/template` et détection des valeurs non traduites
- Casse turque gérée dans la source du catalogue (`İ`/`I`, aucun `strings.ToUpper` en code sur des titres traduits) et vérification du retour à la ligne et de l'alignement des colonnes pour les libellés longs en allemand et en russe
- Invites de confirmation localisées, sélection déterministe par `LANG` / `NCLY_LANG`, scénarios d'invariance JSON octet pour octet et mise à jour de `README.md`

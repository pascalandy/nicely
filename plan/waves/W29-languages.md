---
id: W29
project: NCLY
status: proposed
label: wave:W29
skill_version: "4.5.0"
executor: agent
---

# W29: languages

## Goal

Établir la base i18n multilingue et les contrôles mécaniques de catalogues dans `ncly`, puis livrer le français canadien (`fr-CA`, vouvoiement) dans core, le SDK et les providers officiels livrés sans modifier le contrat machine JSON.

## Exit criteria

- [ ] L'analyseur `sdk/analysis/catalogtext` détecte les chaînes anglaises visibles hors catalogues dans core et `sdk/`, et les chaînes recensées (`sdk/providerrepo/`, `internal/cli/values.go`) sont migrées vers leurs catalogues `en.toml` avec descriptions pour traducteurs
- [ ] `CheckCatalogs` dans `sdk/i18n/rules.go` vérifie la parité exacte des clés ordinaires, la parité des champs de gabarit `text/template`, les formes de pluriel CLDR propres à chaque langue (en remplaçant `checkOneForm`) et l'absence de valeurs laissées en anglais hors glossaire partagé et liste d'exceptions
- [ ] Core, `sdk/` et chaque provider officiel livré disposent d'un catalogue `fr-CA.toml` complet en français québécois (vouvoiement), traduit par agent à partir du glossaire des termes non traduits, avec sélection `LANG=fr_CA.UTF-8` / `fr` / `NCLY_LANG`, repli sûr vers `en` et confirmation `[o/N]` (acceptant `o` et `oui`, plus la politique `y`/`yes` retenue)
- [ ] Les tests unitaires couvrent les règles françaises de pluriel (`0 fichier`) et de format numérique (`1,5 Mo`), les scénarios prouvent l'invariance du contrat JSON entre `en`, `en-XA` et `fr-CA` (codes de sortie, `ok`, codes d'erreur, `next`, nombres, énumérations et identifiants), et `README.md` documente la prise en charge `fr-CA`

## Scope

- Trace [D012](../../docs/north-star/decisions/D012-translatable-from-day-one.md), [D004](../decisions.md) et la fiche stationnée [COR-102](../../docs/backlog/COR-102-canadian-french.md) (`COR-102-T1` à `COR-102-T3`)
- Un fichier TOML par langue (`locales/<tag>.toml`) avec `en.toml` comme source canonique à descriptions obligatoires et repli vers `en` pour toute clé absente ou catalogue illisible (déjà en place dans `sdk/i18n/i18n.go`)
- Ajout de `sdk/analysis/catalogtext` et migration des chaînes anglaises visibles codées en dur dans core et `sdk/` (`sdk/providerrepo/`, `internal/cli/values.go`)
- Glossaire i18n partagé des termes non traduits (`ncly`, noms de commandes, sous-commandes et drapeaux, codes d'erreur et d'avertissement JSON, énumérations, slugs officiels, variables d'environnement, chemins XDG, noms d'outils tiers) et flux de traduction par agent sans service payant
- Évolution de `CheckCatalogs` dans `sdk/i18n/rules.go` : parité des clés ordinaires, parité des champs `text/template` (`{{.Count}}`, `{{.N}}`, `{{.Path}}`), vérification des formes de pluriel CLDR par langue à la place de `checkOneForm` (qui impose `one` partout et bloquerait `ja`, `ko`, `zh`, `id` tout en manquant `few` et `many` en `ru`), et détection des entrées non traduites
- Traduction `fr-CA` complète (français québécois, vouvoiement) pour core, `sdk/` et les providers officiels livrés, confirmation `[o/N]`, tests de pluriel et formats numériques, invariance du contrat JSON et mise à jour de `README.md`

## Changes since original plan

- Élargissement de `W29` de `canadian-french` à `languages` pour établir la base i18n multilingue et les contrôles CLDR par langue avant `W31` et `W32` ([D004](../decisions.md))

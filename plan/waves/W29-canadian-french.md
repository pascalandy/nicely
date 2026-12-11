---
id: W29
project: NCLY
status: proposed
label: wave:W29
skill_version: "4.5.0"
executor: agent
---

# W29: canadian-french

## Goal

Traduire `ncly`, le SDK et les providers officiels livrés en français canadien (`fr-CA`) avec parité complète de catalogues et contrat agent inchangé.

## Exit criteria

- [ ] L'analyseur `sdk/analysis/catalogtext` détecte les chaînes anglaises visibles hors catalogues dans core et `sdk/`, et les chaînes identifiées sont migrées vers leurs catalogues
- [ ] Core, `sdk/` et chaque provider officiel livré disposent d'un catalogue `fr-CA.toml` complet passant les tests de parité contre `en`, la détection `LANG=fr_CA.UTF-8` / `fr`, et la confirmation `[o/N]`
- [ ] Les scénarios prouvent qu'un même appel sous `en`, `en-XA` et `fr-CA` produit les mêmes codes de sortie, `ok`, codes d'erreur, `next`, nombres, énumérations et identifiants d'exécution, et `README.md` indique la prise en charge `fr-CA`

## Scope

- Trace [D012](../../docs/north-star/decisions/D012-translatable-from-day-one.md) et la fiche stationnée [COR-102](../../docs/backlog/COR-102-canadian-french.md) (`COR-102-T1` à `COR-102-T3`)
- Ajout de l'analyseur `sdk/analysis/catalogtext` et migration des chaînes anglaises hors catalogue recensées dans `sdk/providerrepo/` et `internal/cli/values.go`
- Traduction complète `fr-CA` des catalogues de core et du SDK, incluant pages d'aide, drapeaux globaux, libellés d'erreur et confirmations `[o/N]` (`o`/`oui`)
- Traduction complète `fr-CA` des catalogues des providers officiels livrés, sans altérer le contrat machine JSON
- Tests unitaires des règles françaises de pluriel (`0 fichier`) et de format numérique (`1,5 Mo`) dans le paquet i18n, plus une ligne dans `README.md` (autres langues et découpage par dossiers maintenus hors portée)

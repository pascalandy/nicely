---
id: W28
project: NCLY
status: proposed
label: wave:W28
skill_version: "4.5.0"
executor: human
---

# W28: looks-and-themes

## Goal

Choisir et livrer les apparences (`look`), thèmes (`theme`) et la référence générée des clés de configuration pour les humains dans un terminal, tout en gardant la sortie texte brut et JSON identique octet pour octet pour les agents.

## Exit criteria

- [ ] Le PM a tranché les quatre questions sur la maquette publiée `nicely-look-themes` (apparence par défaut, thème par défaut, inclusion de `fancy` et premiers thèmes) et consigné le choix dans [D080](../../docs/north-star/decisions/D080-looks-and-themes.md)
- [ ] Core déclare les clés `look`, `theme` et (si requis) `appearance` dans `sdk/config`, génère la référence des clés depuis cette déclaration et conserve des sorties identiques octet pour octet sur tube, `--no-color` et JSON
- [ ] L'apparence `rich`, les thèmes à couleurs fixes retenus (avec contrôle de contraste) et, si retenue, l'apparence `fancy` passent leurs scénarios testscript et `just check`

## Scope

- Trace [D080](../../docs/north-star/decisions/D080-looks-and-themes.md) et la fiche stationnée [COR-106](../../docs/backlog/COR-106-looks-themes.md) (`COR-106-T1` à `COR-106-T5`)
- Tâche humaine préalable du PM sur la maquette publiée `nicely-look-themes` pour fixer l'apparence par défaut, le thème par défaut, le sort de `fancy` et la liste initiale de thèmes
- Clés de configuration `look` et `theme` dans `sdk/config`, exposition dans `ncly describe` et génération automatique de la référence des clés
- Apparence `rich` dans `sdk/tui` (couleurs et graisse sans bordure) avec garantie d'identité octet pour octet sur flux non stylés
- Thèmes à couleurs fixes (`charm`, `dracula`, `catppuccin` et palettes retenues) avec clé `appearance` (`dark`/`light`) et test de contraste automatisé, sans requête au terminal
- Apparence `fancy` (cadres, tableaux et lignes d'arbre) uniquement si le PM la retient lors du choix initial

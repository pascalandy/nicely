---
id: W801
project: NCLY
status: proposed
label: wave:W801
skill_version: "4.5.0"
executor: agent
---

# W801: custom-providers

## Goal

Concevoir et livrer la prise en charge des providers personnalisés stockés localement par l'utilisateur dans `~/.config/nicely/providers/<name>/` sur macOS et Linux, dans la bande de stationnement `W8xx`.

## Exit criteria

- [ ] Un choix de conception documente le mode de compilation, la version du SDK, la découverte/installation et les contrôles `ncly doctor` pour `~/.config/nicely/providers/<name>/`
- [ ] `ncly` découvre et exécute les providers personnalisés de `~/.config/nicely/providers/<name>/` (en respectant `XDG_CONFIG_HOME`) sur macOS et Linux sans dépôt Git dédié ni fuite vers le graphe d'outils officiel
- [ ] La compétence `nicely-provider` saute le graphe d'outils et `use-nicely` pour un provider personnalisé, et `README.md` publie le prompt de création de provider personnalisé sans ouverture de PR

## Scope

- Trace [D083](../../docs/north-star/decisions/D083-official-and-custom-providers.md), l'idée [COR-642](../../docs/backlog/COR-642-custom-providers.md) et la convention de bande de stationnement `W8xx` consignée dans [D003](../decisions.md)
- Conception de la compilation Go d'un provider personnalisé et de son épinglage de version SDK
- Intégration de `~/.config/nicely/providers/<name>/` dans la découverte ou l'installation locale et dans les diagnostics `ncly doctor`
- Adaptation de la compétence `nicely-provider` afin qu'un provider personnalisé ne modifie ni le graphe d'outils ni la compétence `use-nicely`
- Ajout du prompt de provider personnalisé dans `README.md` (sans création de PR); les providers scripts sans code restent hors portée pour plus tard

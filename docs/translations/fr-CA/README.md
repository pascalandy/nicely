<!-- sha256:50974d55cc1ea02afb0bca6e65e8c05e2c79cc4ed1ebb55d2fc4af755167d4ff of README.md -->
# Nicely

[English](../../../README.md) · **Français (Canada)** · [Español](../es-419/README.md)

![Dessin isométrique d'une personne à son bureau, au bord d'un lac, qui prend une pince sur un panneau d'outils](../../assets/hero-v2a.png)

Une boîte à outils en ligne de commande, composée avec soin, aussi facile à utiliser pour les humains que pour les agents IA. La commande est `ncly`.

Les quatre pages principales sont traduites, mais `ncly` et le reste de la documentation sont en anglais.

## Installer

Sur macOS :

```bash
brew install pascalandy/tap/ncly
```

Sur Linux, installez l'archive à partir de la [page des versions](https://github.com/pascalandy/nicely/releases).
Chaque version contient `ncly` et son provider intégré, `skill`.
Dans une copie du dépôt, `just install` compile `ncly` et tous les providers externes de Nicely.
Consultez [Installer Nicely](installation.md) pour les étapes sur Linux, la complétion du shell et les providers autonomes.

## Configurer votre agent

Ajoutez cette ligne aux instructions de votre agent, comme `AGENTS.md` ou `CLAUDE.md` :

```text
When asked to use nicely, run ncly skill view nicely
```

Si votre agent charge des skills, copiez tout [le dossier use-nicely](../../../skills/use-nicely/), y compris `references/`, dans son dossier de skills.
Votre agent appelle ensuite `ncly` de lui-même quand vous lui demandez une tâche qu'un provider sait faire.

## Utiliser

Demandez à votre agent :

```text
Use nicely to <your task>.
```

Ou explorez directement les commandes installées :

```bash
ncly --help
ncly describe --json
ncly doctor
```

Dans un terminal, les commandes affichent un formulaire quand il manque une valeur. Avec `--json --no-input`, elles répondent en JSON structuré.
`--help`, `--version` et `ncly completion` produisent toujours du texte.

## Ce que Nicely contient

Nicely combine un petit core en Go et des providers externes nommés `ncly-<slug>` :

- Les commandes du core : `auth`, `completion`, `describe`, `doctor` et `run`, plus le provider intégré `skill`
- Les providers de Nicely, dans `providers/`, pour des tâches comme la transcription, la vidéo, l'audio et les PDF
- Des providers externes autonomes, créés à partir du modèle Copier, comme `ncly-video-convert` et `ncly-image-shrink`

Consultez [les providers de Nicely](../../reference/providers.md) (en anglais) pour la liste complète, les prérequis, les clés et l'état des vérifications.

## Clés

Un provider qui appelle un service payant ou privé a besoin d'une clé, et un humain doit lui en donner l'accès.
Enregistrez la clé dans le trousseau du système, ou passez `<SERVICE>_API_KEY` avec un gestionnaire de secrets comme `fnox exec` :

```bash
ncly auth login deepgram
ncly auth grant deepgram transcript
```

Nicely n'écrit jamais de clé dans un fichier de configuration.
Consultez [Gérer les clés et les accès](cles-et-acces.md) pour SSH, le retrait d'un accès et le diagnostic.

## Documentation

Commencez par le [plan de la documentation](../../INDEX.md) (en anglais), ou allez directement à un guide.

En français :

- [Installer Nicely](installation.md) : Homebrew, archives Linux, complétion et compilation à partir du dépôt
- [Gérer les clés et les accès](cles-et-acces.md) : trousseau du système, variables d'environnement et accès par provider
- [Comment fonctionne Nicely](comment-fonctionne-nicely.md) : core minimal, deux façons de l'utiliser, modèle de provider et niveaux de vérification

En anglais :

- [Commandes et skills](../../reference/commands.md) : commandes du core, options globales, skills intégrés et annulation
- [Providers de Nicely](../../reference/providers.md) : tous les providers du dépôt et les commandes pour les explorer
- [Ajouter un provider officiel](../../how-to/official-provider.md) : proposer ou créer un provider pour un CLI ou une API HTTP

## Vie privée

Les versions actuelles n'envoient aucune télémétrie.
`ncly` contacte un service externe seulement quand une commande que vous lancez en a besoin, comme Deepgram pour `ncly transcript`.
La décision [D085](../../explanation/decisions/D085-logging-and-telemetry.md) (en anglais) prévoit un journal local structuré et une télémétrie pseudonymisée avant la v1.0.0. La télémétrie sera activée par défaut, mais vous pourrez la désactiver.

## Contribuer

Les issues et les pull requests sont les bienvenues. Les pages liées dans cette section sont en anglais.
Lisez [AGENTS.md](../../../AGENTS.md) pour la méthode de travail et les contrôles du dépôt. Le [plan du projet](../../../plan/01-project.md) présente les vagues en cours.

Pour ajouter un provider officiel, commencez par [la demande](../../how-to/official-provider.md#the-prompt).
Les auteurs suivent [le skill de distillation](../../../.agents/skills/distill-a-provider/SKILL.md) et [vérifient leur travail](../../how-to/official-provider.md#check-the-work-at-each-step).
Les réviseurs utilisent la [liste de vérification](../../../.agents/skills/distill-a-provider/review.md).

## Licence

MIT. Consultez [LICENSE](../../../LICENSE).

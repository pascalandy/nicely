<!-- sha256:87574bda5fee2327629bf6954e4ead5e2dd1c5fdaa99588a99e350218703d58f of docs/explanation/how-nicely-works.md -->
# Comment fonctionne Nicely

[English](../../explanation/how-nicely-works.md) · **Français (Canada)** · [Español](../es-419/como-funciona-nicely.md)

Pourquoi Nicely combine-t-il un petit core, des providers externes, un contrat commun et plusieurs niveaux de vérification?

Les pages liées ici sont en anglais.

## Un core minimal et des providers qui s'ajoutent

Nicely suit l'esprit de Pi v1 : un hôte minimal, sans logique de domaine, et des providers qui font les tâches de l'utilisateur.
Le core s'occupe de la découverte, de la validation des arguments, de l'aide et de la complétion. Il fournit aussi `describe`, `doctor`, `auth` et `run`.
Seul `skill` est compilé dans `ncly`, car les agents ont besoin des skills `nicely` intégrés avant d'appeler quoi que ce soit d'autre.

Un provider externe est un exécutable nommé `ncly-<slug>`.
Il se trouve à côté de son manifeste (`ncly-<slug>.toml`), de ses catalogues (`ncly-<slug>.locales/`) et de son skill (`ncly-<slug>.skill/`).
Le core le découvre dans `~/.local/share/nicely/extensions/` et dans `PATH`.
Ajouter un outil ne modifie jamais le core.
Un provider ajoute seulement des commandes. Il ne change jamais le comportement du core ni d'un autre provider.
Consultez [Architecture](../../reference/architecture.md) pour le diagramme complet des couches et la carte des paquets.

## Un seul programme, deux façons de l'utiliser

Les humains et les agents IA appellent les mêmes commandes et obtiennent les mêmes résultats.
Dans un terminal, un argument obligatoire manquant ouvre un court formulaire au clavier. La commande équivalente s'affiche ensuite après `Next time:`.
Dans un pipe, ou avec `NCLY_NO_INPUT=1`, le même appel se termine avec le code 2 et `USAGE_INVALID`. Une suggestion montre la commande complète.
Avec `--json` ou `NCLY_JSON=1`, une commande écrit une ligne JSON sur stdout, ou une erreur structurée sur stderr.
`--help`, `--version` et `ncly completion` produisent toujours du texte.
Les agents se fient aux codes de sortie, aux codes d'erreur stables et aux commandes de `next`, plutôt qu'au texte.

## Noms des providers et domaines partagés

Un provider qui porte le nom d'un outil place ce nom en premier, comme `ncly qpdf check` ou `ncly ffmpeg convert`.
La décision [D071](../../explanation/decisions/D071-tool-named-providers.md) explique ce choix pour les providers officiels.
Des providers autonomes peuvent aussi partager un domaine, chacun avec son propre slug. Par exemple, `video convert` vient de `ncly-video-convert`, et `video subtitle` vient de `ncly-video-subtitle`.
Chacun garde quand même sa configuration, son composant `doctor`, son skill et ses accès aux clés, sous son propre slug.
Quand plusieurs outils distillés servent à la même tâche, [D084](../../explanation/decisions/D084-task-ladders.md) prévoit une chaîne de repli dans un provider. Le [graphe d'outils](../../tool-graph/README.md) ne classe pas les outils.

## Modèle de provider et vérification

`copier.yml` et `template/` créent des dépôts de providers autonomes, liés à une version précise du SDK.
Ces dépôts partagent la même trousse de tests en Go (`sdk/providertest`), les mêmes analyseurs (`sdk/analysis`) et les mêmes contrôles de dépôt (`sdk/providerrepo`).

Trois mécanismes gardent les providers fiables d'une compilation à l'autre :

- **Contrôles de simulation et de publication.** La trousse de tests lance les exemples du manifeste dans des [exécutions isolées](../../reference/contract/owned-runs.md) des variables d'environnement de l'appelant. Elle vérifie qu'une simulation prédit les effets réels et que les codes d'erreur déclarés correspondent aux portées du manifeste. Consultez [Test kit](../../reference/contract/test-kit.md) et [Acceptance cases](../../reference/contract/acceptance-cases.md).
- **Contrôle de fin typé.** Un provider autonome consigne sa préparation et ses revues indépendantes dans `intake.toml` et `review.toml`. `just finish` refuse un constat ouvert ou une vue qui n'est plus à jour. `just update VERSION` met à jour un ancien dépôt. Consultez [Finish gate](../../reference/contract/finish-gate.md) et [Provider repository](../../reference/contract/provider-repository.md).
- **Modèles formels et analyseurs.** `just lint` lance les analyseurs `nicelyvet`, comme `sharedstream` et `callerenv`. `just verify-models` vérifie les modèles TLA+ de `verification/tlc.json` avec un programme TLC dont l'empreinte SHA-256 est contrôlée. `just check` lit leur résultat enregistré, sans réseau. Consultez [Analyzers](../../reference/contract/analyzers.md) et [Formal models](../../reference/contract/formal-models.md).

Les providers officiels de `providers/` suivent les étapes de distillation décrites dans [Add an official provider](../../how-to/official-provider.md).
Le travail en cours se trouve dans le [plan du projet](../../../plan/01-project.md), et les idées reportées dans [Deferred ideas](../../reference/ideas.md).

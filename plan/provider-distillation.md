# Distiller un provider officiel avec un petit modèle

Un auteur doit pouvoir répondre à trois questions après une interruption. Quels résultats l'utilisateur a-t-il demandés ? Lesquels ont une preuve valide ? Quelle action reste possible avec les permissions reçues ?

Ce document fixe la cible de [W27B](waves/W27B-provider-distillation.md). Les commandes et les formats proposés ici restent à livrer. Le [protocole des essais](qa.md#provider-distillation) définit la mesure. Le [dossier d'affaires existant](00-business-case.md) garde sa portée initiale.

## Evidence

### Les options ne mesurent pas les résultats

Les trois essais indépendants de qpdf 12.4.2 ont inventorié les mêmes 140 options de l'aide. Les registres associent les options à des résultats différents.

| Tentative | Jobs de classe `command` testés | Jobs internes testés | Hors portée | Traitement de `--accessibility` |
|---|---:|---:|---:|---|
| [579](https://github.com/pascalandy/nicely/pull/579) | 106 | 23 | 15 | Job de chiffrement distinct |
| [580](https://github.com/pascalandy/nicely/pull/580) | 46 | 87 | 10 | Réglage interne |
| [582](https://github.com/pascalandy/nicely/pull/582) | 56 | 11 | 12 | Variante du chiffrement à 256 bits |

Pour reproduire la comparaison, lire les registres aux révisions `945f4b3b`, `e4a2da18` et `992a0fcb`. Comparer l'union des options à `qpdf --help=all`, en respectant la casse et en excluant la notation générique `--option`. Un test du chiffrement qui passe une option prouve son acceptation. Il faut observer la propriété résultante pour en prouver l'effet.

Sur `9d7817a0`, les sept registres comptaient 325 jobs testés et 80 exclusions. Les 325 références renvoyaient à 212 fonctions de test. Ces unités ne sont pas interchangeables. L'[exemple HandBrake](../providers/handbrake/progress.toml) reliait 14 preuves à des accolades. La preuve de `inspect-media` chez mpv pointait sur une ligne vide. Le déplacement de lignes a fragilisé les références.

### Régressions à conserver

| Provider | Cas de référence | Résultat observable |
|---|---|---|
| [qpdf](../providers/qpdf/live_tuning_test.go) | La vague perd un job interne | 66 preuves valides sur 67 attendues, même si les 140 options restent présentes |
| [mpv](../providers/mpv/review_fixes_test.go) | Un format produit des fichiers annexes | Le refus conserve le fichier voisin et identifie l'option |
| [ffmpeg](../providers/ffmpeg/client/exit.go) | Le programme sort avec 0 et décrit un échec | Le client identifie le diagnostic et refuse le faux succès |
| [HandBrake](../providers/handbrake/live_scan_preset_test.go) | Un ajout de texte déplace une assertion | Son identifiant reste résolu. La preuve de la révision et le lien vers l'assertion restent distincts |
| [Editly](../providers/editly/live_safety_errors_test.go) | Un serveur virtuel occupe déjà l'écran choisi comme absent | Le cas négatif vérifie sa précondition sans dépendre de `:99` |
| [Subliminal](../providers/subliminal/client/review_fixes_r3_test.go) | Un sous-titre et une vidéo partagent le même fichier par lien physique | L'essai refuse l'écrasement et conserve le contenu source |
| [Auto-Editor](../providers/autoeditor/live_whisper_test.go) | Le CLI existe et le modèle Whisper manque | Le diagnostic de QA nomme le modèle manquant avant le test. Aucun succès ne lui est attribué |

Le relevé initial sur Linux a exercé 288 des 289 tests live principaux. Le téléchargement public de Subliminal est resté hors essai. Le passage de ces tests ne certifie aucune future migration.

## Ownership

Le cœur continue de découvrir les providers, de distribuer les appels et de vérifier leurs réponses. Le [SDK](../docs/north-star/architecture.md#code-map) conserve les garanties communes. Le client du provider demeure le seul point d'appel de l'outil. Une répétition payante ou un effet non réversible relève du [contrat d'exécution](../docs/north-star/contract/operations.md).

La distillation appartient à l'outillage du dépôt. Son registre décrit le travail de l'auteur. Le journal d'une commande dans `sdk/record` décrit l'exécution d'un utilisateur. Aucun état de construction ne doit modifier le contrat public de `ncly`.

Les [modèles de revue](../verification/review/README.md) et de [terminaison du template](../verification/finish/README.md) protègent leurs propres règles. La nouvelle table de transitions couvre les providers officiels. Elle réutilise les contrôles communs du kit selon [D067](../docs/north-star/decisions/D067-share-verification-rules.md).

La première livraison vise les providers Go de CLI. Elle préserve les parcours HTTP et GraphQL existants. Elle laisse le pilote TypeScript, les providers personnalisés, le remplacement du template et la distribution binaire à leurs chantiers respectifs.

## Selection

| Objet | Critère | Exemple |
|---|---|---|
| Outil | Exécutable nommé par l'utilisateur, distinct du paquet et du nom public | ImageMagick, `magick` et `imagemagick` |
| Job | Résultat que l'utilisateur peut demander et vérifier séparément | Extraire des pages |
| Variante | Même résultat avec un comportement distinct à vérifier | Inverser les pages |
| Paramètre | Valeur qui règle ce résultat | Plage de pages |
| Job interne | Capacité dont dépend un autre job, avec une preuve propre | Lire la page suivante, contrôler le décodage d'un mot de passe |
| Exclusion | Motif admis par le [registre](../.agents/skills/distill-a-provider/progress.md#keys) | Une autre orthographe documentée de la même opération |

Une option peut demander un scénario de sûreté sans devenir un job. Pour chaque option, exemple et opération des sources, conserver un lien vers le résultat, la variante, le paramètre, l'usage interne ou le motif d'exclusion. Une variante obligatoire sans assertion empêche de vérifier le job. Les combinaisons sans effet distinct ne multiplient pas les jobs.

Le nom public respecte la grammaire du manifeste. Une correspondance explicite du graphe tranche les alias. Une collision ou une ambiguïté bloque la création avec les candidats. `rg` désigne ripgrep et ne doit jamais sélectionner `ripgrep-all`. Un provider déjà présent arrête la création ordinaire. Seule une demande d'extension ou d'actualisation réouvre ce provider.

Avant le code, conserver les mots de l'utilisateur, la version et l'empreinte des sources, les identifiants attendus et leurs dépendances internes. Ce témoin est indépendant des statuts modifiables. Son absence, son altération ou une sélection vide empêchent le verdict. Seule une nouvelle décision explicite de périmètre peut le remplacer. Elle conserve le lien vers la sélection précédente.

Pour `Jobs: all`, retenir tous les résultats admissibles. Pour une demande restreinte, conserver les jobs non choisis dans l'inventaire, hors vague. Le total attendu vient du témoin. Le numérateur est l'intersection des identifiants attendus avec ceux qui ont une preuve valide. Signaler séparément les doublons, les absences, les ajouts et les exclusions. Un surplus ne compense jamais un manque.

## State model

### Jobs

Les cinq [statuts existants](../.agents/skills/distill-a-provider/progress.md#statuses) restent le vocabulaire du registre.

| Départ | Arrivée | Condition et preuve |
|---|---|---|
| Nouvelle ligne | `missing` | Source identifiée et aucune preuve de commande |
| `missing` | `implemented` | Le manifeste, le gestionnaire et `describe` concordent. Un usage interne nomme son consommateur |
| `implemented` | `tested` | Toutes les assertions obligatoires ont réussi contre l'outil réel |
| `missing`, `implemented`, `tested` | `blocked` | Un obstacle documenté empêche le prochain contrôle. Préciser le responsable et la cause expurgée |
| `blocked` | `missing` ou `implemented` | Le prérequis est rétabli. L'existence de la capacité détermine la destination. La preuve reste à obtenir |
| `tested` | `implemented` | Une preuve devient invalide, un contrôle échoue ou le comportement change |
| `implemented` | `missing` | La commande ou l'usage disparaît. Le job demeure attendu |
| `missing` | `out-of-scope` | Le motif est autorisé et justifié. Un retrait de la sélection exige une décision humaine |
| `out-of-scope` | `missing` | Le motif ne tient plus. Une nouvelle vague exige un choix explicite |

Une lecture ou la répétition du même événement conserve le résultat. Toute autre transition est refusée sans modifier le registre. Une ligne testée ne conserve aucune erreur active. Les diagnostics passés restent dans les preuves historiques.

### Tentative

Calculer la phase à partir du premier prérequis manquant. Une tentative identifie son outil, sa sélection et son environnement. La reprise conserve son identifiant, ses permissions et son compteur de revues. Elle ne peut emprunter les preuves d'une autre tentative.

| Phase | Ce qui reste à obtenir | Suite normale |
|---|---|---|
| `intake` | Les faits sourcés, les versions, l'accès, la cible et les expériences gratuites | `inventory` |
| `inventory` | Une correspondance pour chaque opération, option et exemple | `scoped` |
| `scoped` | La sélection figée et non vide permet de commencer | `implementing` |
| `implementing` | Le client, la table d'erreurs, les commandes et le skill du provider | `verifying` |
| `verifying` | Les assertions live, les scénarios de refus, les inscriptions et le nettoyage | `reviewing` |
| `reviewing` | Un verdict indépendant et favorable sur la révision courante | `ready` |
| `ready` | Tous les critères de FR-19 sont satisfaits | Aucune publication implicite |
| `blocked` | Plus aucune action indépendante possible. Nommer l'obstacle et le prochain acteur | Première phase incomplète après résolution |
| `stopped` | Budget épuisé ou arrêt explicite | La reprise respecte [D007](decisions.md#d007-bound-the-review-of-one-distillation-attempt) |

Un échec de revue renvoie à la première phase touchée. Une autorisation de prolongation vaut pour une seule ronde. Une cinquième revue défavorable laisse la tentative arrêtée. Une approbation périmée ne couvre jamais le changement suivant.

Le modèle TLA+ doit vérifier les invariants du verdict, de l'isolation et du budget. Comparer sa table au code. Une configuration témoin sans garde de sélection doit accepter à tort 66 sur 66. Les autres contre-exemples ciblent une preuve étrangère, une correction non revue et une sixième ronde. Conserver chaque trace attendue.

## Evidence contract

Le registre conserve une version de format et une version du contrat de distillation. Une correction de prose ne change aucune de ces versions. Une règle incompatible exige une migration explicite. Pour les sept registres historiques, conserver le SHA du skill comme provenance. Une référence `fichier:ligne` seule ne prouve aucune exécution.

Un reçu relie l'identifiant de tentative, la sélection, la révision testée, le binaire et ses fichiers annexes à l'outil et à sa version. Pour chaque job et variante, il nomme le test et l'assertion stables, les entrées vérifiables, le résultat attendu, le résultat observé et le statut. Le reçu porte aussi les contrôles du nettoyage. L'audit peut retrouver les sorties expurgées hors du dépôt.

- Un test partagé peut prouver plusieurs jobs si chacun a sa propre assertion exécutée. Un nom de fonction, une aide, une simulation ou un test ignoré ne suffisent pas
- Le diagnostic distingue une preuve absente, un échec, une mauvaise cible et une preuve ancienne. Une assertion déplacée reste identifiable. Une révision modifiée exige une nouvelle revue
- La reprise peut réutiliser un résultat inchangé si la sélection, les entrées pertinentes et les empreintes concordent. Le reçu de la nouvelle révision identifie le reçu antérieur et la raison de sa réutilisation. En cas de doute, rejouer le test
- Une actualisation compare les versions sur demande. Une opération nouvelle reste hors vague. Un retrait est signalé sans effacer son historique. Appliquer les verdicts de [refresh.md](../.agents/skills/distill-a-provider/refresh.md)
- Une erreur publie son code et sa cause expurgée. Les reçus excluent les clés, les données privées et les chemins propres à la machine

Les règles communes de [review.md](../.agents/skills/distill-a-provider/review.md) et de [gaps.md](../.agents/skills/distill-a-provider/gaps.md) doivent concorder. En particulier, `out-of-credit` est un obstacle valide. Un prompt interactif impossible à désactiver conserve le motif d'exclusion `interactive`.

## Agent interface

Les six opérations suivantes sont des cibles pour les recettes du dépôt. Elles ne créent aucun verbe public de `ncly`.

| Entrée prévue | Effet observable |
|---|---|
| `just distill init <outil>` | Résoudre l'identité, vérifier les prérequis et préparer une tentative isolée. Une collision laisse l'existant intact |
| `just distill status <outil>` | Lire l'état et donner une seule prochaine action, sans mutation |
| `just distill check <outil>` | Valider hors ligne le schéma, le périmètre et les preuves disponibles. Une ligne incomplète valide reste visible |
| `just distill live <outil>` | Vérifier la cible avant tout effet. Exécuter les scénarios autorisés avec le binaire contrôlé et produire les reçus |
| `just distill review <outil>` | Rassembler les contrôles et les constats. Conserver l'identité du réviseur, la ronde, l'autorisation éventuelle et la révision |
| `just distill finish <outil>` | Expliquer chaque refus. Sortir avec 0 seulement si le verdict est `ready`. Ne rien publier |

Dans ces exemples, le répertoire de travail identifie la tentative. Une sélection ambiguë doit échouer avant toute action. Le statut suivant illustre une perte du job interne qpdf.

```json
{
  "tool": "qpdf",
  "wave": 1,
  "phase": "implementing",
  "expected": 67,
  "tested": 66,
  "missing": ["tuning-password-file"],
  "blocked": [],
  "review_round": 2,
  "ready": false,
  "next": {"job": "tuning-password-file", "action": "restore-job"}
}
```

Le scénario conserve la commande qui utilise cette option. Le lien du job avec sa vague doit être rétabli avant de vérifier à nouveau sa preuve. Une donnée invalide donne un diagnostic avec fichier, champ et correction possible. Un obstacle humain indique l'action précise à relayer. Le récapitulatif final inclut les cinq compteurs, même à zéro, les exclusions et les constats ouverts.

## Author journey

Les [huit étapes](../.agents/skills/distill-a-provider/SKILL.md#steps) restent le parcours de référence. Chaque étape ne demande que les faits nécessaires à son contrôle. Le modèle reçoit les résultats structurés du dépôt et les règles de l'étape courante. Il garde le jugement sur la sémantique du résultat.

1. Identifier l'outil, la cible et les permissions. Vérifier séparément les programmes et données nécessaires à la QA
2. Établir les faits à partir de l'aide, des manuels et d'expériences sans écriture ni facturation
3. Inventorier les résultats et figer la sélection. Refuser une déduction fondée sur le coût
4. Vérifier le client typé et sa table d'erreurs. Pour un outil qui écrit seulement, utiliser une sonde gratuite sans effet. À défaut, expliciter la limite et réserver la première écriture à la cible jetable
5. Préparer le manifeste, le catalogue, les commandes et le skill. Construire dans les dossiers XDG de la tentative. Contrôler le chemin résolu, le binaire et les fichiers annexes
6. Exercer chaque résultat avec le vrai outil. Vérifier les codes, les sorties, les effets et le nettoyage. Préparer les inscriptions au graphe et à `use-nicely` dans la copie candidate avant la revue
7. Comparer les preuves et la revue indépendante sur la même révision. Sans réviseur disponible, indiquer ce blocage
8. Calculer le verdict et le rapport à partir des mêmes faits. Appliquer séparément les permissions de livraison

Exemple de demande restreinte à essayer par les deux entrées une fois W27B livrée :

```text
Tool: ImageMagick (magick)
Jobs: Convert a JPEG image to WebP
```

L'absence de `Consent` refuse les quatre permissions externes. Le texte copié et le point d'entrée du dépôt doivent exprimer les mêmes choix. Un accord pour installer les dépendances sans sudo ne permet aucune lecture en production. Une lecture gratuite autorisée sans sandbox ne permet ni écriture ni facturation. Les opérations locales temporaires restent confinées à la tentative.

## Qualification

Le [banc d'essai](qa.md#provider-distillation) conserve l'énoncé, la grille indépendante et les règles de calcul. Les exécutions de référence vérifient les outils avant les essais des agents. Le rapport sépare un défaut de l'outil, un manque de prérequis, un défaut du provider et un échec de la procédure.

Les cinq CLI éprouvent cinq risques différents. Une moyenne de réussites ne suffit pas si un CLI échoue à chaque tentative. Les essais mesurent une capacité sur cette sélection de jobs. Ils ne démontrent ni une couverture de toutes les combinaisons possibles ni l'autonomie sur tout CLI.

La première démonstration montre la perte d'un job et le refus de conclure. Une deuxième montre la reprise après correction sous le même identifiant. La dernière rend visibles les résultats de l'évaluation, les interventions et les limites.

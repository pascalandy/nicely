---
id: W27B
project: NCLY
status: proposed
label: wave:W27B
skill_version: "4.6.0"
executor: agent
---

# W27B: provider-distillation

## Goal

Un agent peut créer ou reprendre un provider officiel, connaître la prochaine action et prouver que chaque job demandé fonctionne avec le vrai CLI.

## Exit criteria

- [ ] **FR-17** Le contrôle hors ligne valide les sept registres migrés. Il refuse une vague en double, un type invalide et la perte d'un job demandé, même interne. Le cas qpdf de [D006](../decisions.md#d006-insert-w27b-before-expanding-the-provider-catalog) signale le job manquant sur 67
- [ ] **FR-18** Deux tentatives simultanées du même outil vérifient chacune leur binaire et nettoient leur seule cible. Aucun essai ne modifie l'installation courante ou ne dépasse les permissions accordées
- [ ] **FR-19** Le verdict calculé `ready` exige une preuve valide pour chaque job choisi et chaque vague antérieure, une cible propre et une revue indépendante favorable sur la révision courante. Les tests de transitions couvrent le [budget de revue](../decisions.md#d007-bound-the-review-of-one-distillation-attempt). La publication exige un accord distinct
- [ ] **FR-20** Le [prompt](../../docs/official-provider.md#the-prompt) et le [skill](../../.agents/skills/distill-a-provider/SKILL.md) donnent le même périmètre, les mêmes permissions et la même prochaine action à demande identique. Après interruption ou changement de version, les preuves encore valides restent utilisables
- [ ] **NFR-06** Le [banc d'essai sur cinq CLI](../qa.md#provider-distillation) atteint son seuil d'autonomie sans faux succès ni dépassement des permissions. Le rapport distingue le coût de la distillation de celui des revues

## Scope

- Définir le nom du provider, l'exécutable et ses alias. Distinguer résultat métier, variante, paramètre et usage interne. Comparer les options et les exemples des sources à cet inventaire. Figer la sélection humaine avant le code, conformément à [D077](../../docs/north-star/decisions/D077-grade-the-chosen-wave.md)
- Rendre [COR-635](../../docs/backlog/COR-635-progress-validator.md) exécutable dans `just check`. Valider les types, les identifiants, les exclusions motivées et les champs de chaque statut. Une migration conserve les preuves vérifiables et signale celles à refaire
- Isoler les binaires, le `PATH`, les dossiers XDG, les données de test et le nettoyage par tentative. Déclarer les prérequis de QA. Séparer les permissions d'installation des dépendances, de lecture en production, d'installation permanente et de publication
- Dériver l'état de la tentative des [statuts des jobs](../../providers/skill/nicely-provider/progress.md#statuses), des preuves et de la revue. Vérifier les transitions par modèle et par tests. Contrôler les vagues antérieures, le client unique, les inscriptions et le nettoyage avant le verdict final
- Outiller les huit étapes du [skill de construction](../../providers/skill/nicely-provider/SKILL.md). Une commande du dépôt donne en JSON le périmètre attendu, les écarts par job, la prochaine action et le verdict. Le prompt court distingue création, reprise de la même tentative et [actualisation](../../providers/skill/nicely-provider/refresh.md). Mettre à jour `verify-nicely` pour ces parcours
- Évaluer le parcours complet après livraison des contrôles. Les essais portent sur des providers Go officiels de CLI. Les providers personnalisés restent dans [W801](W801-custom-providers.md)

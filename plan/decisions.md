# NCLY : Décisions du plan

Ce journal consigne les décisions de structure du plan sous `plan/` (espace `D001`, `D002`, distinct des décisions d'architecture de [docs/north-star/decisions/](../docs/north-star/decisions/README.md)).

## D001: Décomposition initiale en deux vagues (W26 et W27) et coexistence avec le backlog

- Date: 2026-12-10
- Trigger: décomposition initiale (Procédure A)
- Decision: Structurer l'initiative en deux vagues, `W26` (`local-logging-foundation`, `active`, `executor: agent`) et `W27` (`outbound-telemetry-worker`, `planned`, `executor: human`), en démarrant la numérotation à `W26` et en faisant coexister `plan/` avec [docs/backlog/](../docs/backlog/README.md).
- Why: Pascal a approuvé explicitement la dérogation à deux vagues (plutôt que 3 à 7 par défaut) après 6 rondes d'alignement et 4 rondes de conseil multi-modèles : `W26` livre une tranche locale complète et immédiatement prête pour les agents sans bloquant humain, tandis que `W27` regroupe la télémétrie sortante et le Worker Cloudflare dépendant des choix humains (domaine Cloudflare, projet PostHog US, secrets `fnox`). La numérotation à `W26` prolonge proprement les livraisons figées M00 à M23 ainsi que M24 et M25. La coexistence avec `docs/backlog/` est entérinée par [D085](../docs/north-star/decisions/D085-logging-and-telemetry.md).
- Affects: `W26` (nouvelle), `W27` (nouvelle), `01-project.md`

## D002: Dérogation au point de maturité CI baseline (RWP_18)

- Date: 2026-12-10
- Trigger: dérogation PM (point de maturité CI baseline)
- Decision: Dispenser `W26` d'une tâche initiale de mise en place CI baseline (`RWP_18`), tout en conservant `Verify: just check` sur chaque tâche agent.
- Why: Le dépôt `pascalandy/nicely` possède déjà [AGENTS.md](../AGENTS.md), un [justfile](../justfile) complet avec `just check` et `just signoff`, et une configuration [lefthook.yml](../lefthook.yml) pré-commit/pré-push. Les prérequis outillage propres à `plan/` (`limits.go`, `docs.go`, `scripts/check.sh`, `D085` et `observability.md`) ont déjà été livrés avant la décomposition initiale. Le point de maturité `RWP_19` reste honoré par la tâche `E04-T04`, qui met à jour la compétence `.agents/skills/verify-nicely/` pour le nouveau domaine `log`.
- Affects: `W26`

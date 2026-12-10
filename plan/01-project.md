# NCLY : Projet

## Summary

- Objectif : doter `ncly` d'une journalisation locale structurée (`log`) et d'une télémétrie produit sortante pseudonyme (`telemetry`) via un Worker Cloudflare Alchemy v2 vers PostHog Cloud US, sans ajouter aucune dépendance Go externe ([BC §1](00-business-case.md#1-objectif-et-portée))
- Parties prenantes : Pascal (PM et mainteneur), utilisateurs humains de `ncly`, agents IA opérant `ncly` en mode JSON ([BC §1](00-business-case.md#1-objectif-et-portée))
- Critères de succès : SC1 journal local 2 fichiers 1 Mo sans dépendance externe ni dérive de contrat; SC2 point d'observation unique complet sans double comptage `skill` et avec sous-appels `agent`; SC3 fail-closed `custom`/shadow et nettoyeur RE2 + filtrage structuré `--doctor`; SC4 commandes `ncly log` conformes et vérifiées Linux/macOS; SC5 commandes `ncly telemetry`, `notice-pending`, garde-fous et flusher détaché avec `last_flush`/`retry_after` distincts; SC6 Worker Cloudflare Alchemy v2 auditable vers PostHog US et CI sans jeton Cloudflare ([BC §2](00-business-case.md#2-critères-de-succès))
- Contraintes : zéro dépendance Go externe, hygiène dépôt public (`.gitleaks.toml`), conformité [D085](../docs/north-star/decisions/D085-logging-and-telemetry.md), suppression d'état interne hors [COR-629](../docs/backlog/COR-629-os-trash.md), déploiement Worker manuel via `fnox exec`, `just check` et `just signoff` sans jeton Cloudflare ([BC §5](00-business-case.md#5-contraintes-et-décisions-de-gouvernance))
- Hors-portée : canal d'erreur mode humain inter-processus pré-SDK TypeScript, `provider_version`, `install_method`, `is_headless`, `session_id`, `gzip`, événement `doctor.finished`, édition TOML `ncly telemetry enable|disable`, nettoyage de remotes Git, `ncly feedback` distant et collecte de texte libre `stderr` ([BC §6](00-business-case.md#6-hors-portée))
- Source : [Business case](00-business-case.md) · Agent file : [AGENTS.md](../AGENTS.md)
- QA machine : `mini`

## Open questions

1. Domaine Cloudflare de l'endpoint d'ingestion (`https://ingest.<domain>/v1/events`) : choix réservé au PM pour `W27` (`E05`) → asked to PM
2. Projet PostHog Cloud US : création et récupération de la clé d'ingestion par le PM pour `W27` (`E05`) → asked to PM
3. Secrets `fnox` (`POSTHOG_API_KEY`, `CLOUDFLARE_API_TOKEN`, `CLOUDFLARE_ACCOUNT_ID` et identifiants d'état Alchemy v2) : approvisionnement dans la voûte par le PM pour `W27` (`E05`) → asked to PM

## Limits

- Task : un module ou ≤ 8 fichiers, ≤ ~400 lignes modifiées, ≤ 5 critères d'acceptation, aucune décision ouverte.
- QA : QA intermédiaire lorsqu'une épopée dépasse 5 tâches ou s'étend sur plus de 2 lots avec une tranche visible; ≤ 8 scénarios QA par tâche QA.
- Recalibrated : décomposition initiale (`W26`)

Next IDs: E09, D003

## Waves

| ID | Name | Goal | Status | File |
|---|---|---|---|---|
| W26 | local-logging-foundation | Livrer le journal local structuré, le filtrage fail-closed, le nettoyeur RE2, les commandes `ncly log` et la mise à jour de `verify-nicely` | active | [W26](waves/W26-local-logging-foundation.md) |
| W27 | outbound-telemetry-worker | Livrer la télémétrie sortante pseudonyme, le flusher détaché, les commandes `ncly telemetry`, le Worker Cloudflare Alchemy v2 et la documentation publique | planned | [W27](waves/W27-outbound-telemetry-worker.md) |

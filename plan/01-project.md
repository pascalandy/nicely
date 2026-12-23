# NCLY : Projet

## Summary

- [D003](decisions.md) regroupe les vagues de Nicely dans ce plan. Le [dossier d'affaires](00-business-case.md) couvre `W26` et `W27`. Chaque vague suivante cite ses sources
- Priorité du PM ([D011](decisions.md#d011-close-w27b-and-pivot-to-sdk-plumbing-and-three-verb-distillation)) : [W27B](waves/W27B-provider-distillation.md) est close sur son acquis (`E09`–`E11`, `E12-T01`–`T07`, `E13-T01`–`T04`) et le banc synthétique Haiku/Terra (`D010`) est retiré. `W26` reste suspendue pendant la refonte `sdk/` + `just distill start|status|verify` + skill unifié. [Dossier de conception](provider-distillation.md) · [Protocole de QA](qa.md#provider-distillation) · [Reprise de W26](waves/W26-local-logging-foundation.md#changes-since-original-plan)
- Priorité courante ([D012](decisions.md#d012-deliver-the-twelve-languages-before-w26-w27-w28-and-w30)) : livrer [W29](waves/W29-i18n.md), puis [W31](waves/W31-more-languages.md), puis [W32](waves/W32-cjk-languages.md) avant `W26`, `W27`, `W28` et `W30`
- Critères de W27B : SC7 conserve la sélection des jobs, SC8 isole chaque tentative, SC9 exige des preuves actuelles, SC10 guide la reprise et SC11 mesure le coût et l'autonomie sur cinq CLI. [Critères de sortie](waves/W27B-provider-distillation.md#exit-criteria)
- Objectif (`W26`–`W27`) : doter `ncly` d'une journalisation locale structurée (`log`) et d'une télémétrie produit sortante pseudonyme (`telemetry`) via un Worker Cloudflare Alchemy v2 vers PostHog Cloud US, sans ajouter aucune dépendance Go externe ([BC §1](00-business-case.md#1-objectif-et-portée))
- Parties prenantes : Pascal (PM et mainteneur), utilisateurs humains de `ncly`, agents IA opérant `ncly` en mode JSON ([BC §1](00-business-case.md#1-objectif-et-portée))
- Critères de succès (`W26`–`W27`) : SC1 journal local 2 fichiers 1 Mo sans dépendance externe ni dérive de contrat; SC2 point d'observation unique complet sans double comptage `skill` et avec sous-appels `agent`; SC3 fail-closed `custom`/shadow et nettoyeur RE2 + filtrage structuré `--doctor`; SC4 commandes `ncly log` conformes et vérifiées Linux/macOS; SC5 commandes `ncly telemetry`, `notice-pending`, garde-fous et flusher détaché avec `last_flush`/`retry_after` distincts; SC6 Worker Cloudflare Alchemy v2 auditable vers PostHog US et CI sans jeton Cloudflare ([BC §2](00-business-case.md#2-critères-de-succès))
- Contraintes : zéro dépendance Go externe pour l'observabilité, hygiène dépôt public (`.gitleaks.toml`), conformité [D085](../docs/north-star/decisions/D085-logging-and-telemetry.md), suppression d'état interne hors [COR-629](../docs/ideas.md#core-ideas), déploiement Worker manuel via `fnox exec`, `just check` et `just signoff` sans jeton Cloudflare ([BC §5](00-business-case.md#5-contraintes-et-décisions-de-gouvernance))
- Hors-portée (`W26`–`W27`) : canal d'erreur mode humain inter-processus pré-SDK TypeScript, `provider_version`, `install_method`, `is_headless`, `session_id`, `gzip`, événement `doctor.finished`, édition TOML `ncly telemetry enable|disable`, nettoyage de remotes Git, `ncly feedback` distant et collecte de texte libre `stderr` ([BC §6](00-business-case.md#6-hors-portée))
- Sources complémentaires : [décisions du plan](decisions.md), [décisions d'architecture](../docs/north-star/decisions/README.md) et [fiches de référence](../docs/ideas.md) · Agent file : [AGENTS.md](../AGENTS.md)
- QA machine : `mini`

For epic closure, follow [verification.md](../docs/north-star/rules/verification.md#close-an-epic).

## Open questions

1. Domaine Cloudflare de l'endpoint d'ingestion (`https://ingest.<domain>/v1/events`) : choix réservé au PM pour `W27` (`E05`) → asked to PM
2. Projet PostHog Cloud US : création et récupération de la clé d'ingestion par le PM pour `W27` (`E05`) → asked to PM
3. Secrets `fnox` (`POSTHOG_API_KEY`, `CLOUDFLARE_API_TOKEN`, `CLOUDFLARE_ACCOUNT_ID` et identifiants d'état Alchemy v2) : approvisionnement dans la voûte par le PM pour `W27` (`E05`) → asked to PM

## Limits

- Task : un module ou ≤ 8 fichiers, ≤ ~400 lignes modifiées, ≤ 5 critères d'acceptation, aucune décision ouverte.
- QA : QA intermédiaire lorsqu'une épopée dépasse 5 tâches ou s'étend sur plus de 2 lots avec une tranche visible; ≤ 8 scénarios QA par tâche QA.
- Recalibrated : décomposition initiale (`W26`)

Next IDs: E17, D013

## Waves

| ID | Name | Goal | Status | File |
|---|---|---|---|---|
| W27B | provider-distillation | Vérifier le périmètre, les preuves et la revue d'un provider officiel (acquis livré ; banc synthétique retiré par [D011](decisions.md#d011-close-w27b-and-pivot-to-sdk-plumbing-and-three-verb-distillation)) | done | [W27B](waves/W27B-provider-distillation.md) |
| W29 | i18n | Établir la base i18n multilingue et les contrôles CLDR mécaniques, puis livrer `fr-CA` dans core, le SDK et les providers officiels livrés sans altérer le contrat agent | active | [W29](waves/W29-i18n.md) |
| W31 | more-languages | Livrer les sept langues latines et cyrilliques (`es`, `pt-BR`, `de`, `it`, `tr`, `id`, `ru`) sur la base i18n de `W29` sans altérer le contrat agent | planned | [W31](waves/W31-more-languages.md) |
| W32 | cjk-languages | Livrer les quatre langues CJK (`zh-Hans`, `zh-Hant`, `ja`, `ko`) sur la base i18n de `W29` avec rendu double largeur vérifié et contrat agent inchangé | planned | [W32](waves/W32-cjk-languages.md) |
| W26 | local-logging-foundation | Livrer le journal local structuré, le filtrage fail-closed, le nettoyeur RE2, les commandes `ncly log` et la mise à jour de `verify-nicely` | planned | [W26](waves/W26-local-logging-foundation.md) |
| W27 | outbound-telemetry-worker | Livrer la télémétrie sortante pseudonyme, le flusher détaché, les commandes `ncly telemetry`, le Worker Cloudflare Alchemy v2 et la documentation publique | proposed | [W27](waves/W27-outbound-telemetry-worker.md) |
| W28 | looks-and-themes | Choisir et livrer les apparences (`look`), thèmes (`theme`) et la référence générée des clés de configuration pour humains sans altérer le contrat agent | proposed | [W28](waves/W28-looks-and-themes.md) |
| W30 | aur-package | Publier le paquet AUR `ncly-bin` à chaque release GoReleaser et vérifier son installation et sa complétion bash sur Omarchy | proposed | [W30](waves/W30-aur-package.md) |
| W801 | custom-providers | Concevoir et livrer les providers personnalisés dans `~/.config/nicely/providers/<name>/` (bande de stationnement `W8xx`) | proposed | [W801](waves/W801-custom-providers.md) |

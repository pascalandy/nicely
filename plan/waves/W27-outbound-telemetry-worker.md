---
id: W27
project: NCLY
status: proposed
label: wave:W27
skill_version: "4.5.0"
executor: human
---

# W27: outbound-telemetry-worker

## Goal

Livrer la télémétrie produit sortante pseudonyme (`ncly telemetry status|inspect|reset-id`), le spool atomique et le flusher détaché `ncly-telemetry-flush`, le proxy Cloudflare Worker Alchemy v2 dans `infra/telemetry/` vers PostHog Cloud US, les vérifications CI sans jeton et la documentation publique.

## Exit criteria

- [ ] SC5 : `ncly telemetry status|inspect|reset-id`, la porte de préavis interactif `notice-pending`, les garde-fous `DO_NOT_TRACK`, CI, dev-build et owned-runs, le spool atomique (`<= 500` fichiers), `install_id` UUIDv4 atomique et `ncly-telemetry-flush` (délai max 4 s, fichiers `telemetry/last_flush` et `telemetry/retry_after` distincts) passent la matrice de concurrence, de cooldown et de zéro régression (§8.3–§8.5) sur Linux (`om1`) et macOS (`mini`).
- [ ] SC6 : Le proxy Cloudflare Worker Alchemy v2 dans `infra/telemetry/` valide chaque événement individuellement, applique `Cloudflare.RateLimit` avant retrait IP, transmet vers PostHog Cloud US (`$process_person_profile: false`, `$geoip_disable: true`, `$ip: null`) avec acquittement strict, passe `just check-infra` sans jeton Cloudflare (y compris l'assertion allowlists Worker >= CLI), et la documentation publique (`docs/telemetry.md`, `README.md`, `vision.md`, `programs-that-ncly-runs.md`, `providers.md`, skill `nicely`) reflète exactement le système livré.

## Scope

- [E05](https://github.com/pascalandy/nicely/issues/589) couvre les prérequis humains et la validation de la pile Alchemy
- [E06](https://github.com/pascalandy/nicely/issues/590) couvre le proxy Cloudflare et les contrôles CI sans jeton
- [E07](https://github.com/pascalandy/nicely/issues/591) couvre la file locale et l'envoi détaché
- [E08](https://github.com/pascalandy/nicely/issues/592) couvre les commandes, le préavis, la documentation et la vérification

## Changes since original plan

W27 conserve sa place après W26 ([D008](../decisions.md#d008-prioritize-w27b-and-pause-w26)).
Les [définitions des épopées](../suspended/W27-outbound-telemetry-worker.md) restent disponibles pour rétablir le statut `planned` avec les mêmes issues.

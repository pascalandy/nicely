---
id: W30
project: NCLY
status: proposed
label: wave:W30
skill_version: "4.5.0"
executor: human
---

# W30: aur-package

## Goal

Publier automatiquement le paquet AUR `ncly-bin` à chaque release GoReleaser et vérifier son installation ainsi que la complétion bash sur Omarchy.

## Exit criteria

- [ ] Le PM dispose d'un compte AUR et d'une clé de release dédiée configurés selon [#448](https://github.com/pascalandy/nicely/issues/448)
- [ ] `.goreleaser.yaml` active la publication dans sa section `aurs` (retrait de `skip_upload: true`) et `just release-check` valide le paquet généré
- [ ] `yay -S ncly-bin` sur Omarchy installe la version publiée avec complétion `ncly <Tab>` en bash selon [#449](https://github.com/pascalandy/nicely/issues/449), et la compétence `release-nicely` documente la publication AUR

## Scope

- Trace [D015](../../docs/north-star/decisions/D015-macos-and-linux.md), [D024](../../docs/north-star/decisions/D024-dynamic-completions.md), la fiche stationnée [COR-105](../../docs/backlog/COR-105-aur-package.md) (`COR-105-T1` et `COR-105-T2`), ainsi que `#448` et `#449`
- Tâche humaine préalable du PM : création du compte AUR et approvisionnement de la clé de release selon `#448`
- Activation de l'envoi AUR dans `.goreleaser.yaml` (retrait de `skip_upload: true`) et validation par `just release-check`
- Mise à jour de la compétence `.agents/skills/release-nicely/SKILL.md` pour refléter la publication AUR
- Vérification de bout en bout de l'installation `yay -S ncly-bin` et de la complétion dynamique bash sur Omarchy selon `#449`

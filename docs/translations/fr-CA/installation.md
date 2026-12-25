<!-- sha256:3236ad33e5459a92edec8b2516463cbc80509c1b4a4ab9b596bc8cfc0d9bf298 of docs/how-to/installation.md -->
# Installer Nicely

[English](../../how-to/installation.md) · **Français (Canada)** · [Español](../es-419/instalacion.md)

Comment installer `ncly` sur macOS ou Linux, avec la complétion du shell et les providers?

Les versions publiées sur Homebrew et GitHub contiennent `ncly` et son provider intégré, `skill`.
Pour installer les providers externes de ce dépôt, compilez-les à partir d'une copie du dépôt avec `just install`.
La page [Providers de Nicely](../../reference/providers.md) (en anglais) donne la liste complète.

## Installer

Sur macOS :

```bash
brew install pascalandy/tap/ncly
```

Sur Linux, téléchargez l'archive correspondant à votre architecture à partir de la [page des versions](https://github.com/pascalandy/nicely/releases).
Décompressez l'archive dans un dossier vide, puis installez `ncly` et ses fichiers de complétion :

```bash
install -Dm755 ncly ~/.local/bin/ncly
install -Dm644 completions/ncly.bash ~/.local/share/bash-completion/completions/ncly
install -Dm644 completions/_ncly ~/.local/share/zsh/site-functions/_ncly
install -Dm644 completions/ncly.fish ~/.config/fish/completions/ncly.fish
```

Vérifiez l'installation :

```bash
ncly --version
ncly doctor
```

## Complétion du shell

Homebrew installe automatiquement la complétion pour zsh, bash et fish.
Les commandes pour Linux de la section [Installer](#installer) écrivent dans les dossiers par défaut de chaque shell.
Assurez-vous que `~/.local/bin` se trouve dans votre `PATH`.
Si vos dossiers XDG sont personnalisés, copiez les fichiers de complétion dans les dossiers que lit votre shell.
Pour zsh, ajoutez `fpath=(~/.local/share/zsh/site-functions $fpath)` à `~/.zshrc`, avant l'appel de `compinit`.

Pour une configuration manuelle, lancez `ncly completion <shell> --help` :

- Dans bash, lancez `eval "$(ncly completion bash)"`, car bash 3.2 de macOS ignore `source <(...)`. Installez `bash-completion` pour bash 3.2, ou `bash-completion@2` pour bash 4.2 et les versions suivantes
- Dans zsh, lancez `eval "$(ncly completion zsh)"` après `compinit`, car le script appelle `compdef`
- Dans fish, écrivez le résultat de `ncly completion fish` dans `~/.config/fish/completions/ncly.fish`

## Compiler à partir du dépôt

Dans une copie du dépôt, avec Go et `just`, lancez `just install`.
La commande compile `ncly` dans `~/.local/bin/`, ou dans `$XDG_BIN_HOME` si cette variable contient un chemin absolu.
Elle compile tous les providers externes de `providers/` dans `~/.local/share/nicely/extensions/`. Si `XDG_DATA_HOME` contient un chemin absolu, elle utilise plutôt `$XDG_DATA_HOME/nicely/extensions/`.

Pour compiler seulement certaines cibles, indiquez `ncly` ou le nom des dossiers de providers :

```bash
just install agent
just install ncly qpdf ffmpeg
```

Une cible inconnue arrête la commande avant toute compilation et affiche les noms valides.
Lancez `ncly doctor <provider>` pour vérifier les programmes requis et la configuration de chaque provider.

## Providers hors de Nicely

Un provider autonome, comme `ncly-video-convert`, s'installe à partir d'une étiquette de version de son propre dépôt, avec Go et `just`.
Lisez [Release and install](../../reference/contract/providers.md#release-and-install) (en anglais) pour les commandes exactes.
Les agents peuvent lancer `ncly skill view nicely-providers` pour les étapes d'installation, de compilation et de désinstallation.

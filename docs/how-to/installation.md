# Installation

**English** · [Français (Canada)](../translations/fr-CA/installation.md) · [Español](../translations/es-419/instalacion.md)

How do you install `ncly` on macOS or Linux, with shell completion and providers?

Releases on Homebrew and GitHub ship `ncly` with its bundled `skill` provider.
To install the external first-party providers in this repository, build from a checkout with `just install`.
See [First-party providers](../reference/providers.md) for the full list of in-repo providers.

## Install

On macOS:

```bash
brew install pascalandy/tap/ncly
```

On Linux, download the archive for your architecture from the [releases page](https://github.com/pascalandy/nicely/releases).
Extract the archive into an empty folder, then install `ncly` and its shell completions:

```bash
install -Dm755 ncly ~/.local/bin/ncly
install -Dm644 completions/ncly.bash ~/.local/share/bash-completion/completions/ncly
install -Dm644 completions/_ncly ~/.local/share/zsh/site-functions/_ncly
install -Dm644 completions/ncly.fish ~/.config/fish/completions/ncly.fish
```

Verify the installation:

```bash
ncly --version
ncly doctor
```

## Shell completion

Homebrew installs completions for zsh, bash, and fish automatically.
The Linux commands in [Install](#install) write to default shell folders.
Ensure `~/.local/bin` is on your `PATH`.
If you use custom XDG folders, copy the completion files into the folders your shell reads.
For zsh, add `fpath=(~/.local/share/zsh/site-functions $fpath)` to `~/.zshrc` before `compinit` runs.

For manual setup, run `ncly completion <shell> --help`:

- In bash, run `eval "$(ncly completion bash)"`, because macOS bash 3.2 ignores `source <(...)`. Install `bash-completion` for bash 3.2 or `bash-completion@2` for bash 4.2 and later
- In zsh, run `eval "$(ncly completion zsh)"` after `compinit`, because the script calls `compdef`
- In fish, write `ncly completion fish` into `~/.config/fish/completions/ncly.fish`

## Build from a checkout

From a checkout with Go and `just`, run `just install`.
It builds `ncly` into `~/.local/bin/`, or `$XDG_BIN_HOME` when that variable holds an absolute path.
It builds all external providers in `providers/` into `~/.local/share/nicely/extensions/`, or `$XDG_DATA_HOME/nicely/extensions/` when `XDG_DATA_HOME` holds an absolute path.

To build specific targets, pass `ncly` or provider folder names:

```bash
just install agent
just install ncly qpdf ffmpeg
```

An unknown target fails before any build and prints the valid names.
Run `ncly doctor <provider>` to check each provider's required programs and configuration.

## Providers outside Nicely

A standalone provider outside this repository, such as `ncly-video-convert`, installs from its own repository at a release tag using Go and `just`.
Read [Release and install](../reference/contract/providers.md#release-and-install) for exact commands.
Agents can run `ncly skill view nicely-providers` for install, build, and removal steps.

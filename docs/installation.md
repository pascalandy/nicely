# Installation

How do you install `ncly` on macOS or Linux, with its shell completion and its providers?

## Install

On macOS:

```bash
brew install pascalandy/tap/ncly
```

On Linux, download the archive for your architecture from the [releases page](https://github.com/pascalandy/nicely/releases). Extract it into an empty folder, then put `ncly` and its completions where your shell finds them:

```bash
install -Dm755 ncly ~/.local/bin/ncly
install -Dm644 completions/ncly.bash ~/.local/share/bash-completion/completions/ncly
install -Dm644 completions/_ncly ~/.local/share/zsh/site-functions/_ncly
install -Dm644 completions/ncly.fish ~/.config/fish/completions/ncly.fish
```

## Shell completion

Homebrew installs the completions for zsh, bash, and fish. The Linux commands of [Install](#install) target the default folders. Bash also needs the bash-completion package, and with custom XDG folders, use the folders that your shell reads instead. `~/.local/bin` must be on your `PATH`. For zsh, add `fpath=(~/.local/share/zsh/site-functions $fpath)` to `~/.zshrc` before `compinit` runs.

For a manual setup, `ncly completion <shell> --help` shows the commands. In bash, load the script with `eval "$(ncly completion bash)"`, because the bash 3.2 of macOS reads nothing from `source <(...)`. The bash script needs the bash-completion package, which Homebrew names `bash-completion` for bash 3.2 and `bash-completion@2` for bash 4.2 and later. In zsh, run `eval "$(ncly completion zsh)"` after `compinit`, because the script calls `compdef`. The redirect into `"${fpath[1]}/_ncly"` works only when you can write to that folder. Otherwise, use the `eval` line, or another folder of `fpath` that you can write to.

## Build from a checkout

From a checkout, with Go and `just`, run `just install`. It builds `ncly` into `~/.local/bin/`, or into `$XDG_BIN_HOME` when that holds an absolute path, as `uv tool install` does. It builds the official providers, such as `agent` and `transcript`, into `~/.local/share/nicely/extensions/`, or into `$XDG_DATA_HOME/nicely/extensions/` when `XDG_DATA_HOME` holds an absolute path. To build only some of them, name them: `just install agent` keeps the installed `ncly`, and `just install ncly agent` builds both. A name is `ncly`, or the folder of an official provider in `providers/`. An unknown name fails before any build and lists the valid names. The `agent` provider uses the login of an installed Codex, which `ncly doctor agent` checks. The `transcript` provider needs `uv` and Python 3.12 or later, which `ncly doctor transcript` checks, with the cookies of Arc when the config selects it.

## Providers outside Nicely

A provider repository outside Nicely, such as `ncly-video-convert`, installs from its repository at a release tag, with Go and `just`. [Release and install](north-star/contract/providers.md#release-and-install) gives the commands, and `ncly skill view nicely-providers` gives them to an agent, with the steps that remove a provider.

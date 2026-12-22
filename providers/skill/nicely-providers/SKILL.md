---
name: nicely-providers
description: Use to install, build, or remove an ncly provider.
---

# Nicely providers

## Install a provider

[Release and install](https://github.com/pascalandy/nicely/blob/@NCLY_REVISION@/docs/north-star/contract/providers.md#release-and-install) holds the install rule:

> A user installs a fixed version with `git clone --branch <tag> <repository>`, then `just install` in the clone, which need Go and `just`.
> For an annotated tag, Git can warn that the tag `is not a commit!`, then note a detached HEAD: the clone holds the tagged commit.
> `ncly describe <root> --json` then confirms the install.

For the repository `github.com/OWNER/REPO` at its highest release tag TAG:

```sh
git clone --branch TAG https://github.com/OWNER/REPO
cd REPO && just install
```

`git ls-remote --tags --refs --sort=-v:refname https://github.com/OWNER/REPO` lists the tags, highest first. Then run `ncly describe ROOT --json`, such as `ncly describe video convert --json`, and `ncly skill view SLUG`. The install grants no key.

## Install a missing prerequisite

1. Keep the `PREREQ_MISSING` error of the call, or the failed check, with its `hint` and `next`. Then run `ncly doctor SLUG --json`. Add each failed check with that code for a program that `ncly describe PATH --json` lists under `requires.bins`. Count each program once
2. Tell the user in plain words what is missing and what you will install. Name no `ncly` command, then ask once for all of it
3. After a yes, run each `next` that needs no rights of the system, as its words and without a shell. Say "prerequisite 2 of 3" before each one
4. Relay to the human each `next` that holds `sudo`, `doas`, `pkexec`, or `su`, each one that you cannot judge, and each `hint` without `next`. A key, a grant, and a login stay with the human too
5. After a no, stop and say what stays missing. Otherwise, run `ncly doctor SLUG --json` again. While a check of step 1 still fails, say which and stop. For an answer that held a `run_id`, follow `ncly skill view nicely-runs` before any repeat. Otherwise, repeat the call that failed

## Build a provider

To distill a tool into an official provider of the Nicely repository, use `.agents/skills/distill-a-provider/SKILL.md` in a checkout of that repository. A provider repository outside Nicely still starts from the provider template at VERSION. Replace VERSION with the release tag that `ncly --version` prints, such as `v0.24.0`. A development build prints a pseudo-version instead, such as `v0.24.1-0.20261030091907-8355631969d4`. For a pseudo-version, use its commit as VERSION: the 12 characters after its last hyphen, such as `8355631969d4`. The domain names a family of work, such as `video`, and the optional name identifies one job, such as `convert`. Neither names the wrapped tool. For a whole-domain provider, omit `--data name=NAME` and both `-NAME` suffixes.

```sh
uv tool run copier@9.19.1 copy --vcs-ref VERSION --defaults --data domain=DOMAIN --data name=NAME --data module=github.com/me/ncly-DOMAIN-NAME gh:pascalandy/nicely ncly-DOMAIN-NAME
```

Then build each command with the `nicely-provider-template` skill of the new repository, from the first command. That skill is in `.agents/skills/nicely-provider-template/`, and `AGENTS.md` gives the reading order and the recipes. [Providers](https://github.com/pascalandy/nicely/blob/@NCLY_REVISION@/docs/north-star/contract/providers.md) holds the rules of a provider.

## Update a provider repository

Run `just update VERSION` on a clean, committed Git tree, with a target Nicely tag released after `v0.27.0` as VERSION. For an older repository, bootstrap from its root when its update recipe holds a script or cannot find the updater:

```sh
go -C "$(go mod download -json github.com/pascalandy/nicely@VERSION | sed -n 's/^[[:space:]]*"Dir": "\(.*\)",$/\1/p')" run ./sdk/providerrepo/cmd/providerrepo update VERSION "$PWD"
```

A repository rendered at `v0.27.0` or earlier stops at `go mod tidy` while its own Go files import `sdk/extension`, `sdk/extensiontest`, or `sdk/extensionrepo`. Rename them to `sdk/provider`, `sdk/providertest`, and `sdk/providerrepo`, rename `Extension` to `Provider`, then rerun the bootstrap command with `--continue`. On a conflict, resolve each file and mark it with `git add`. Remove each `.rej` file, then run the printed bootstrap command with `--continue`. Success ends with `just check`. [Update a provider](https://github.com/pascalandy/nicely/blob/@NCLY_REVISION@/docs/north-star/contract/update-a-provider.md) holds the recovery rules, and the first build after an update from a template before `just finish`.

## Remove a provider

`just install` puts a provider in the `extensions` folder: `nicely/extensions` in the data folder, such as `~/.local/share/nicely/extensions`. `ncly doctor extensions --json` gives the `path` of each provider that it finds.

1. Move its four files out of that folder, such as to the trash: `ncly-SLUG`, `ncly-SLUG.toml`, `ncly-SLUG.locales/`, and `ncly-SLUG.skill/`. In a clone of the provider whose `just --list` shows `uninstall`, `just uninstall` does it
2. Run `ncly describe ROOT --json`. It answers `NOT_FOUND`, unless a provider that the removed one hid now takes the root
3. The removal keeps the keys and the grants. For each grant, `ncly doctor` then warns `GRANT_UNUSED`: relay its `next`, `ncly auth revoke SERVICE SLUG`, to the human

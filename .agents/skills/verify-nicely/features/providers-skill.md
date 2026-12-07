# providers-skill

`providers-skill` is the `nicely-providers` skill that `ncly` bundles. An agent reads it to create a provider repository from the template, to install a provider at a release tag, and to remove one. It also gives the steps that install a missing prerequisite. [template.md](template.md) drives the repository that its command renders.

## Sub-features

- `template-command` gives the command that creates a provider repository, in the `nicely-providers` skill, with the VERSION of a development build
- `template-install-command` gives the commands that install a provider repository at a release tag, in the `nicely-providers` skill
- `revision-links` use the release tag for bundled documentation, or main in a development build
- `template-remove-command` gives the steps that remove a provider, in the `nicely-providers` skill
- `prerequisite-steps` gives the steps that install a missing prerequisite once the user agrees, in the `nicely-providers` skill

## How to get to it (user POV)

- `ncly skill view nicely`, which names `ncly skill view nicely-providers`
- `ncly skill view nicely-providers`

## Driving it with verify.sh

Preconditions:

- A new run from `just verify`, whose Doctor step passed

- **Template command.** Run `just verify step "$run" providers-skill skill view nicely`. Exit 0, and it names `ncly skill view nicely-providers`. Then run `just verify step "$run" providers-skill skill view nicely-providers`. Exit 0. The skill holds the section `## Build a provider`, and in its code block the line `uv tool run copier@<version> copy --vcs-ref VERSION --defaults --data domain=DOMAIN --data name=NAME --data module=github.com/me/ncly-DOMAIN-NAME gh:pascalandy/nicely ncly-DOMAIN-NAME`. `<version>` is the one of the line `copier :=` in `template/justfile`. The section also holds `For a pseudo-version, use its commit as VERSION`, and a line that starts with ``Then build each command with the `nicely-provider-template` skill of the new repository``.
- **Install command.** In the output of `skill view nicely-providers`, the skill holds the section `## Install a provider`. It quotes the install rule, in a line that starts with `> A user installs a fixed version with`. Its code block holds the lines `git clone --branch TAG https://github.com/OWNER/REPO` and `cd REPO && just install`, and the text names `ncly describe ROOT --json`.
- **Remove command.** In the output of `skill view nicely-providers`, the skill holds the section `## Remove a provider`. It names `ncly doctor extensions --json`, the four files `ncly-SLUG`, `ncly-SLUG.toml`, `ncly-SLUG.locales/`, and `ncly-SLUG.skill/`, `just uninstall`, `NOT_FOUND`, and `GRANT_UNUSED`.
- **Prerequisite steps.** In the output of `skill view nicely`, one line names `PREREQ_MISSING` and `ncly skill view nicely-providers`. In the output of `skill view nicely-providers`, the skill holds the section `## Install a missing prerequisite`. Its five steps name `ncly doctor SLUG --json`, `ask once`, and `prerequisite 2 of 3`. A `next` that holds `sudo` stays with the human.

- **Revision links.** In a development or pseudo-version build, each Nicely `blob/` link in `skill view nicely-providers` uses `main`. For a release-version check, build the same source into `$run/build/ncly` with `go build -ldflags '-X github.com/pascalandy/nicely/internal/cli.version=v0.26.0' -o "$run/build/ncly" ./cmd/ncly`. Run `just verify step "$run" providers-skill --version`, then `just verify step "$run" providers-skill skill view nicely-providers`. Every Nicely `blob/` link now uses `v0.26.0`. Quote both outputs and the build flag; this is a test build, not a published release.

## Gotchas

- The skill comes with the `ncly` of the run, so this feature needs no `prepare`

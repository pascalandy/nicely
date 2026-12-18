## 5. Prerequisites

See [prerequisites](../prerequisites.md).

- **Programs can be installed.** Expect a `[programs.<name>]` table with `version` and `install` for each name of `requires.bins`. Run `ncly doctor <tool> --json`, and expect a check for each program that is not `conditional`
- **A clean PATH fails with a fix.** For a provider that declares a program that is not `conditional`, run `env -i HOME="$HOME" PATH="$(mktemp -d)" "$(command -v ncly)" doctor <tool> --json`. Expect exit 78. Expect a failed check with `PREREQ_MISSING` and a hint for each program that is not `conditional`. Then run, with the same prefix, one call of the wave that runs such a program. Expect `PREREQ_MISSING` with exit 78, never exit 1. Skip this part when no call of the wave runs one
- **The install matches the tool graph.** For a tool that `docs/tool-graph/graph.toml` lists, expect each install command of the graph in `[programs.<name>].install`, and the tool `distilled` with the name of the provider
- **Each install command shows who runs it.** Read each command of `install`. Expect `sudo` as the first word of each command that needs it, and a `brew` command for macOS
- **Python runs through uv.** Run `rg -n '^\[programs\.(python|pip)' $P/manifest.toml`, then `rg -n '\b(python3?|pip3?)\b' $P --glob '!*.md'`. Expect no hit outside a `uv` call
- **Each ephemeral runner is pinned.** Run `rg -n '\b(uvx|npx|bunx|pnpm dlx|uv tool run)\b' $P`. Expect an exact version in each hit, such as `ruff@0.14.6`. Expect an offline probe of that package in preparation and in the status command
- **A login has a probe.** For a tool that keeps its own login, read the status command. Expect a probe that only reads, the network only under `--live`, and no interactive login


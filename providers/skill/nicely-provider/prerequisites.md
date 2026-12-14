# Access and prerequisites

This file holds the tools of the steps, the access branches, and the test target of step 1 of the `nicely-provider` skill. It also holds the program rules of its step 5. A provider declares what it needs. An agent installs it with the consent of the end user, as [D078](../../../docs/north-star/decisions/D078-install-with-consent.md) decides.

## The tools of the steps

The steps run `git`, `go`, `just`, `jq`, `rg`, and `yq` of `mikefarah/yq`. For a CLI, they also run the tool. Check each one with `<name> --version`, or `go version` for Go. Check QA fixtures and models separately. A working program may still lack required data.
Install missing dependencies only after initialization with the saved dependency grant.
Use only attempt-owned paths without sudo. Verify each resolved path and version.
Otherwise report the missing prerequisite, its owner and its fix.

## Access

Find how the tool lets a caller in, then follow one branch:

- **No access.** The tool lets any caller in. Declare no key
- **One API key.** The final message asks the human to store the key with its smallest scope, as `ncly skill view nicely-auth` says. Declare its service in `requires.keys`. A grant binds to the path of the installed executable. So the human grants the key at the end of step 5
- **The login of the tool itself.** Declare no key. The human logs in outside `ncly`, and the provider never starts an interactive login. Its status command probes the login with a call that only reads, as [Status command](../../../docs/north-star/contract/status-command.md) defines. A failed probe is a failed check with an own code of exit 78, whose hint names the login command
- **OAuth with a refresh token that rotates.** Stop and tell the human. Version 1 has no place to write the new token back

Read the `access` of the tool in `docs/tool-graph/graph.toml`, as its README defines it.
When the graph has no access for the tool, verify it on the pricing page of the tool, and write it in the graph.
When the access is `paid`, the final message says that the live tests of the tool may bill.
State the access in the skill of the provider, so an agent knows before a call whether it needs an account or a payment.

## A service without a sandbox

Check the saved `production_read` grant before any production request.
Allow only free reads of the exact approved service within its published limits.
Block every write or billable job. Record the missing sandbox in `last_failure`.
Never create or clean up test entities on production.

## Programs

For each program that a command runs:

1. Name it in `requires.bins`, and give it a `[programs.<name>]` table, as [Manifest](../../../docs/north-star/contract/manifest.md) defines. Use only the fields that the manifest has today
2. Set `version` to the version that the live tests of the wave passed against, unless the tool documents an older minimum
3. In `install`, give one command per package manager that doctor knows. Take each command from the install of the tool in `docs/tool-graph/graph.toml`. When the graph lacks it, add it there. Start each command that needs it with the word `sudo`
4. Mark the program `conditional` when only some configs or calls need it. Preparation then checks it when a call selects it, and the status command when the config selects it

[Required programs](../../../docs/north-star/core-spec.md#required-programs) says how doctor checks a program, and what its failed check holds.

- **Current.** The tool is current when its version is between the `version` of the manifest and the `tool_version` of the row of the job. Doctor checks `version` on the machine. A check against the latest release runs only under `--live`
- **Python.** Run Python only through `uv`. Declare `uv`, and never `python3`
- **Ephemeral runners.** Run a package through `uvx`, `npx`, or `pnpm dlx` only at an exact version, such as `uvx ruff@0.14.6`. Preparation probes that package without the network, such as `uvx --offline ruff@0.14.6 --version`, and answers `PREREQ_MISSING` before any download. The status command probes it too
- **Foundational tools.** A tool that other providers need, such as `uv`, `pnpm`, `go`, or `bun`, becomes a provider of its own. Until then, a provider that needs one keeps its table to `version`, `probe`, and `install`, and holds no code that installs it. [COR-632](../../../docs/backlog/COR-632-provider-graph.md) would replace the table with a dependency on that provider

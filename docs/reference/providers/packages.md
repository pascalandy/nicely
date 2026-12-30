# Bun, Go, and Python projects, builds, and packages

Inspect projects and prepare files offline. The uv run, tool run and build commands execute project or package code after confirmation.

Bun installs local archives in a new copy of your project. It keeps scripts disabled and leaves the input unchanged.

Go writes a new project copy after confirmation. Use trusted source trees because their code can run with your permissions.

Mise works on an explicit TOML file, executable or local plugin in a temporary project. Preview with `--dry-run` and use `--force` only after reviewing the input. Configuration, tasks and plugin scripts can run with your permissions and reach the network. Results go to a new path. Private state and task history are discarded.

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `bun` | external | `bun` | none | none | Bundle JS or TS, compile native programs, list installed packages, pack projects, or install and change local dependencies in a new project copy | Distilled; verified with `just distill verify` |
| `go` | external | `go` | none | none | Inspect, build and test local Go projects offline | Distilled; verified with `just distill verify` |
| `mise` | external | `mise` | none | none | Inspect tasks, format mise configuration and run trusted local tools | Distilled; verified with `just distill verify` |
| `uv` | external | `dirname`, `python3`, `realpath`, `uv` | none | none | Inspect Python projects, workspaces and uv installations offline | Distilled; verified with `just distill verify` |

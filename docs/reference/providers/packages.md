# Bun, Go, and Python projects, builds, and packages

Inspect projects and prepare files offline. The uv run, tool run and build commands execute project or package code after confirmation.

Bun tests package changes in a temporary project. It builds local archives from package names and versions without changing your project.

Go writes a new project copy after confirmation. Use trusted source trees because their code can run with your permissions.

This page is part of [First-party providers](../providers.md).

## First-party providers

| Provider | Kind | Required programs | Conditional programs | Keys | Summary | Verification state |
|---|---|---|---|---|---|---|
| `bun` | external | `bun` | none | none | Bundle JS or TS, compile native programs, list installed packages, pack projects, or check install, add, remove and update in a temporary local project | Distilled; verified with `just distill verify` |
| `go` | external | `go` | none | none | Inspect, build and test local Go projects offline | Distilled; verified with `just distill verify` |
| `uv` | external | `dirname`, `python3`, `realpath`, `uv` | none | none | Inspect Python projects, workspaces and uv installations offline | Distilled; verified with `just distill verify` |

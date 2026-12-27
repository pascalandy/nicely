---
name: bun
description: Bundle JS or TS, compile native programs, list installed packages, pack projects, or check install, add, remove and update in a temporary local project.
---

# Bun

Use Bun 1.4.5 locally without an account, key, or payment.

- Use `ncly bun build` for a single JavaScript bundle from a JS or TS entry point
- Use `ncly bun compile` for a standalone program for this machine. New files have no execute bit. Review the program before granting execute permission
- Use `ncly bun list` in a project with a Bun lockfile to see direct packages present in node_modules. The installed manifest supplies each version. Missing packages are omitted
- Use `ncly bun pack` at the package root to archive the project without running lifecycle scripts. Check the package file list first and keep archives outside the project

Choose a fresh destination and dry-run writes first. Builds disable macros and automatic installs. A dry run checks paths and Bun availability. Only execution checks the build or archive contents.

## Check local package changes

Use a local JSON file such as `old.json` containing only `{"name":"qa-dep","version":"1.0.0"}`. Use lowercase unscoped names and numeric major.minor.patch versions. Each call creates its own temporary project and archives only this metadata. It leaves your project untouched and runs no lifecycle scripts.

- `ncly bun install old.json` installs a declared archive
- `ncly bun add old.json` adds the archive to an empty project
- `ncly bun remove old.json` installs the archive first and checks its removal
- `ncly bun update old.json new.json` installs the first archive and synchronizes to the second. Give the same name and a different version. This does not discover releases

With `--json`, read `name`, `before` and `after`. An empty version means the package was absent. URLs, servers, scripts, dependencies and registry requests are unsupported.

`installed_before` and `installed_after` indicate whether the module was present. `version_changed` compares both version strings, including transitions to or from absence.

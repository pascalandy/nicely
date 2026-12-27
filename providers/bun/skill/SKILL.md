---
name: bun
description: Bundle JS or TS, compile native programs, list installed packages, pack projects, or install and change local dependencies in a new project copy.
---

# Bun

Use Bun 1.4.5 locally without an account, key, or payment.

- Use `ncly bun build` for a single JavaScript bundle from a JS or TS entry point
- Use `ncly bun compile` for a standalone program for this machine. New files have no execute bit. Review the program before granting execute permission
- Use `ncly bun list` in a project with a Bun lockfile to see direct packages present in node_modules. The installed manifest supplies each version. Missing packages are omitted
- Use `ncly bun pack` at the package root to archive the project without running lifecycle scripts. Check the package file list first and keep archives outside the project

Choose a fresh destination and dry-run writes first. Builds disable macros and automatic installs. A dry run checks paths and Bun availability. Only execution checks the build or archive contents.

## Work on a project copy

Replace the former name/version JSON arguments with a project directory and a fresh output path outside it. Use a named project with a standard JSON package.json, direct dependencies on project-relative .tgz files (./ or file:./), and optionally a matching Bun 1.4.5 text lock. Use unscoped lowercase names starting with a letter. If present, the project version must have numeric major, minor and patch components. Supply a clean source without node_modules, links, other lock formats, .npmrc or bunfig.toml. Workspaces, trustedDependencies, extra dependency groups, packages with binaries, transitive dependencies, registry lookups and remote sources are unsupported. Scripts stay disabled.

- `ncly bun install app install-out --dry-run` previews installing declared local archives
- `ncly bun add app change-2.0.0.tgz add-out --dry-run` previews adding an archive from the project
- `ncly bun remove app change remove-out --dry-run` previews removing one direct dependency
- `ncly bun update app change change-2.0.0.tgz update-out --dry-run` previews replacing one dependency with a different version of the same package

Omit `--dry-run` to publish. Read `output` for the new directory. For add, remove and update, `name` identifies the dependency, `before` is the original archive version and `after` is the installed version. Empty means absent. `version_changed` compares those values and `installed_after` reports final presence. The old `installed_before` field is gone because the source is a clean tree. Install can cover many packages and returns only `output`.

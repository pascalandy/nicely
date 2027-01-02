---
name: mise
description: Inspect and format mise projects, explore tasks, run local tools and install from a local plugin.
---

# mise

Use mise 2026.12.16 or later. No account or payment is needed.
Use version, manual, registry or backends for the installed release, upstream help, bundled tool names or available backends. The manual covers more commands than Nicely exposes.

For every file operation, use a new output path. Preview with --dry-run, inspect the inputs and pass --force only for code you trust. A preview checks paths and prerequisites without loading the project. The preview reports the output path, sets overwrite to false and lists publication and execution checks. A successful write returns the same output path. Even inspection can evaluate configuration. Offline mode limits mise downloads. It does not sandbox code, which can use your permissions to access files or the network.

Use format to save a formatted copy or check to save true or false. Use tasks list for names and tasks info for a description and dependencies. Use tasks deps for a tree and tasks plan for intended calls. Use tasks validate for counts and tasks docs for Markdown. Run executes a named task and saves its nonempty text output. Only the specified TOML is copied into the temporary project. Relative project files are unavailable.

List and where inspect a single supplied program under a local name. Where reports its original file after resolving the private link. Exec runs that copy without arguments and saves its nonempty text output. These commands do not enumerate your machine.

Use install-into for an exact numeric version from a local plugin. Only bin/install and bin/list-all are copied as executable scripts. The new directory receives regular installation files, including at least one executable. Links are refused. Private caches, shims, trust state, logs and task history are discarded.

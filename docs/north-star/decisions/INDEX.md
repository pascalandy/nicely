# Decisions

Each decision records what was decided, why, and what was rejected. It states its rule briefly, and [Principles](../3-principles.md), [contract.md](../../reference/contract.md), [core-spec.md](../../reference/core-spec.md), and the provider specs hold the full rules.

Use the next number for a new decision. Name the file `D0NN-<short-slug>.md` and add a row here.
Start with `status: accepted` between two `---` lines. Follow it with `# D0NN <title>`.
Use level-two headings for Context, Decision, and Consequences. Keep the alternatives and the reasons for rejection.

Until v1.0.0 ships, correct a decision in place. Git and each release tag keep the old text.
From v1.0.0, record each change in a new decision.
Link revisions both ways. A partial revision leaves the earlier decision active.
For a replacement, mark the old record `status: superseded` and add `Replaced by Dxxx` with the new number.
The index marks superseded decisions. All other decisions are accepted.

| Decision | Title |
|---|---|
| [D001](D001-go-cobra-charm.md) | Build from scratch in Go with Cobra and Charm |
| [D002](D002-nicely-and-ncly.md) | Name the project Nicely and the command ncly |
| [D003](D003-domain-first.md) | Put the domain first and keep one verb per action |
| [D004](D004-minimal-core.md) | Keep core minimal and make every domain an extension |
| [D005](D005-extensions-and-taps.md) | Add extensions the Git way and carry them in taps |
| [D006](D006-agents-through-the-cli.md) | Serve agents through the CLI itself |
| [D007](D007-stable-agent-contract.md) | Keep one stable agent contract |
| [D008](D008-one-confirmation-flag.md) | Use one flag for every confirmation |
| [D009](D009-ask-in-a-terminal.md) | Ask in a terminal, fail elsewhere |
| [D010](D010-keychain-or-environment.md) | Keep keys in the keychain or the environment |
| [D011](D011-local-checks.md) | Check locally by default, test live on request, and install nothing |
| [D012](D012-translatable-from-day-one.md) | Make every word of core translatable from day one |
| [D013](D013-go-everywhere.md) | Write core and every extension in Go |
| [D014](D014-public-from-day-one.md) | Publish from the first commit |
| [D015](D015-macos-and-linux.md) | Target macOS and Linux with the same paths |
| [D016](D016-local-ci.md) | Run checks locally and on GitHub, and release by hand |
| [D017](D017-testscript-scenarios.md) | Write acceptance criteria as testscript scenarios |
| [D018](D018-agent-extension.md) | Run agents through the `agent` extension |
| [D019](D019-transcript-extension.md) | Ship transcript as a first-party extension |
| [D020](D020-host-first.md) | Build the extension host before any domain |
| [D021](D021-skill-requirements-file.md) | Move skill requirements to a file |
| [D022](D022-private-docs.md) | Keep docs private by default |
| [D023](D023-shared-and-local-config.md) | Configure with a shared TOML file and a local one |
| [D024](D024-dynamic-completions.md) | Ship completions with dynamic values |
| [D025](D025-docs-layout.md) | Split the docs by question, and plan by rolling waves |
| [D026](D026-english.md) | Write the repository in English |
| [D027](D027-json-answer.md) | Answer in one JSON line with `ok` and `errors` |
| [D028](D028-outside-text.md) | Keep outside text away from agent tools |
| [D029](D029-decide-early.md) | Decide early what is costly to change |
| [D030](D030-trusted-extensions.md) | Treat extensions as trusted code and grant keys one by one |
| [D031](D031-cancel-process-tree.md) | Stop the whole process tree on cancel and keep finished work |
| [D032](D032-run-records.md) | Keep small run records and resume explicitly |
| [D033](D033-one-declaration.md) | Describe a command once for humans and agents |
| [D034](D034-shared-preparation.md) | Use the same preparation for simulation and execution |
| [D035](D035-sync-ownership.md) | Track ownership when synchronizing files |
| [D036](D036-run-record-file.md) | Record each run in one JSON file that its executor locks |
| [D037](D037-summary-operation.md) | Summarize a saved transcript as a new operation |
| [D038](D038-python-protocol.md) | Exchange acknowledged JSON Lines with the Python program |
| [D039](D039-yt-dlp-updates.md) | Let yt-dlp update without a release |
| [D040](D040-wire-contract.md) | Serve extensions through a wire contract and a public Go SDK |
| [D041](D041-first-party-extensions.md) | Keep first-party extensions in the Nicely repository |
| [D042](D042-milestones-and-cards.md) | Plan work as small reviewable units |
| [D043](D043-milestone-versions.md) | Release each shipped backlog item |
| [D044](D044-additive-extensions.md) | Let extensions add commands, never change core |
| [D045](D045-step-effects.md) | Derive retry safety from declared step effects |
| [D046](D046-machine-output-never-asks.md) | Never ask a human for machine output |
| [D047](D047-terminal-process-group.md) | Keep a program that may read the terminal in the process group of ncly |
| [D048](D048-static-manifest-and-catalogs.md) | Describe an extension in a manifest and catalogs beside it |
| [D049](D049-canonical-arguments.md) | Pass an extension its validated call in one canonical form |
| [D050](D050-answer-check.md) | Check an extension's answer before the caller sees it |
| [D051](D051-bundled-child-process.md) | Run a bundled extension as a child of the same ncly binary |
| [D052](D052-caller-run-ids.md) | Let the caller name a run, so that a repeated call continues it |
| [D053](D053-next-command.md) | Give a problem its next command as words |
| [D054](D054-extension-skills-through-describe.md) | Find the skills of installed extensions through ncly describe |
| [D055](D055-completion-values-from-a-list-command.md) | Complete an extension's values from a list command |
| [D056](D056-extension-status-command.md) | Let an extension add doctor checks through its status command |
| [D057](D057-auth-edge-cases.md) | Settle the edge cases of ncly auth with gh, Docker, and clig.dev |
| [D058](D058-grants-by-path.md) | Grant a key to an extension at its path, and let the extension answer what it lacks |
| [D059](D059-no-buttons.md) | Let a human type each answer, and show no button |
| [D060](D060-style-the-plain-text.md) | Style the text that a pipe gets, and let the terminal wrap it |
| [D061](D061-smallest-useful-capability.md) | Ship the smallest useful capability before its variants |
| [D062](D062-copier-template.md) | Ship the extension template in the Nicely repository, tied to the SDK by one version |
| [D063](D063-sdk-test-kit.md) | Let the SDK own the test kit of an extension repository |
| [D064](D064-shared-domains.md) | Let several extensions share a domain, superseded by [D071](D071-tool-named-providers.md) |
| [D065](D065-backlog-items.md) | Release versions and retirement of the legacy backlog folder |
| [D066](D066-refuse-unreadable-variables.md) | Refuse a variable or a language that ncly cannot read |
| [D067](D067-share-verification-rules.md) | Share verification rules and keep extension facts |
| [D068](D068-verification-map.md) | Map each check to an owner and a level |
| [D069](D069-recorded-sessions.md) | Record the sessions of authors and reviewers (retired 2026-12-10), superseded, see [D073](D073-providers-in-the-repository.md) |
| [D070](D070-provider.md) | Call each tool that Nicely distills a provider |
| [D071](D071-tool-named-providers.md) | Name a provider after its tool |
| [D072](D072-provider-languages.md) | Write core in Go, and a provider in Go or in TypeScript with Effect |
| [D073](D073-providers-in-the-repository.md) | Keep each provider in the Nicely repository |
| [D074](D074-distillation-scope.md) | Distill CLIs and HTTP APIs first |
| [D075](D075-on-demand-tools.md) | Keep Nicely for tools that run on demand |
| [D076](D076-rename-before-pilot.md) | Rename extension to provider before the first pilot |
| [D077](D077-grade-the-chosen-wave.md) | Grade a provider on the wave that the human chose |
| [D078](D078-install-with-consent.md) | Install prerequisites with the end user's consent |
| [D079](D079-tool-graph.md) | Keep the tool graph in one TOML file |
| [D080](D080-looks-and-themes.md) | Let the config select a look and a theme for humans |
| [D081](D081-distillation-first-runs.md) | Fix three rules of the distillation skill after its first runs |
| [D082](D082-distill-without-questions.md) | Distill a tool without questions to the human |
| [D083](D083-official-and-custom-providers.md) | Separate official providers from custom providers |
| [D084](D084-task-ladders.md) | Give a task that several tools serve one command and a ladder |
| [D085](D085-logging-and-telemetry.md) | Add local structured logging and opt-out pseudonymous telemetry |
| [D086](D086-translate-the-docs.md) | Translate the docs and keep the CLI in English |
| [D087](D087-page-type-folders.md) | File each doc page in the folder of its type, superseded by [D089](D089-project-direction.md) |
| [D088](D088-trash-cli-exception.md) | Let trash-cli move a user file to the trash itself |
| [D089](D089-project-direction.md) | Keep project direction and decisions together |

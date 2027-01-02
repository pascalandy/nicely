---
status: draft
---

# Why Nicely exists

## Problem

A person wants to convert a video. They may know neither the tool to install nor the flags to use.
On a new machine, an agent that repeats a missing program's install hint leaves the person stuck.
[D078](decisions/D078-install-with-consent.md) records this failure.

A lost answer costs more when a service charges for the work.
If a transcript request reached the service, a second submission can incur a second charge.
The next session needs [evidence of the first attempt](decisions/D032-run-records.md) before it acts.

## People

Pascal builds Nicely for his own work first and publishes it for anyone under the [MIT license](../../LICENSE).
People use the terminal directly or ask an AI agent with a shell to do the job.
Provider authors make a tool available to both audiences through the same CLI.
Maintainers need to diagnose failures without asking users to publish private inputs.

## Expected benefits

- A person can ask for a conversion by task. The agent can find the command, explain missing prerequisites, and request consent to install them
- A person who fills in a form sees the equivalent command and can use it again without the form
- A second session can return verified output or flag an uncertain charge before anyone pays again
- An author can add a tool without changing core. A user can discover it with the same commands as existing tools
- With the planned log, a user can inspect a failure and review a scrubbed report even with outbound telemetry off

## Requirements

### Available today

- **NC-01** People and agents can run the same installed commands on macOS and Linux. [Modes](../reference/contract/modes.md) defines when a form can appear
- **NC-02** A caller can discover inputs, effects, and results before execution. Machine callers can act on [stable codes and JSON](../reference/contract/output.md) without parsing human text
- **NC-03** A caller can preview writes and charges. Overwriting or deleting requires confirmation. Only a human can grant a key to a provider
- **NC-04** A caller can name a recorded run before execution. A repeat [checks saved work](../reference/contract/run-ids.md) and refuses an unsafe repeat while the record exists
- **NC-05** Providers add commands without changing existing commands. An agent can find each installed external provider's skill through the CLI
- **NC-06** People control keys, logins, and privileged installs. Diagnostics give a remedy without installing software
- **NC-07** A person can cancel a command and keep completed work. [Cancellation](../reference/contract/programs-that-ncly-runs.md) defines the platform limits
- **NC-08** Nicely publishes its source and ships dependency notices. The CLI speaks English. [Translations](../how-to/translations.md) cover the introductory pages

### Planned capabilities

- **NC-09** Where several tools serve a task, a user can limit costs and an agent can choose the next tool under [D084](decisions/D084-task-ladders.md)
- **NC-10** A user can keep a [custom provider](decisions/D083-official-and-custom-providers.md) in local configuration without maintaining a branch or opening a public pull request
- **NC-11** A person can select a terminal look without changing the plain text or JSON an agent receives, under [D080](decisions/D080-looks-and-themes.md)

### Planned logging and telemetry

Current builds send no telemetry. [D085](decisions/D085-logging-and-telemetry.md) calls for opt-out pseudonymous telemetry before v1.0.0.
The [original specification](../../plan/00-business-case.md) keeps the detailed schemas, precedence, exclusions, and tests for these IDs.
The [observability contract](../reference/contract/observability.md) defines the data boundaries.

- **FR-01** Each channel defaults on before v1.0.0. Users can disable them separately. Invalid settings fail closed. Local configuration overrides shared values. An empty state path permits no writes. Invalid switch values exit 2. `DO_NOT_TRACK` affects only telemetry
- **FR-02** A dry run may update observability state. It leaves user files, config, keys, grants, and run records unchanged. Owned runs, tests, and release checks disable outbound telemetry and isolate state
- **FR-03** Core observes each eligible final outcome once. It captures core failure codes, failed doctor checks, provider JSON summaries, and exact human-mode exits
- **FR-04** Internal discovery, completion, help, version, flushing, and management of either channel produce no events. Agent subcalls count separately. Only the outer invocation starts delivery
- **FR-05** Core checks official identifiers against manifests, installation paths, and known checks. Exports hide unknown and custom names, flags, commands, and run IDs. Shadowing executables receive the same protection
- **FR-06** The private local JSON Lines log keeps the real provider slug, even for custom providers. It rotates at 1 MB and keeps two files. Passive logging waits at most 100 ms for the lock. A timeout or write failure silently drops the observation
- **FR-07** Reports mask secrets, paths, personal details, and custom names while retaining trailing error text. Private checks and grants expose only filtered IDs, statuses, and codes
- **FR-08** Users can inspect recent history, prepare a report for review without posting it, and clear both logs. Clearing supports preview and requires confirmation. It waits at most 500 ms for the log lock and exits with code 75 on timeout. These internal files bypass the OS trash
- **FR-09** Discovery, schemas, examples, catalogs, bundled guidance, and independent verification cover all log commands
- **FR-10** A human controls the endpoint, accounts, and manual deployment. Credentials stay outside Git and CI. The pinned Alchemy v2 build works without deployment credentials
- **FR-11** The atomic queue holds at most 500 events. Each event keeps its UUIDv7 across retries and carries a hashed installation ID. Only allowed invocation metadata leaves the machine
- **FR-12** Unless users explicitly enable telemetry, the first interactive notice precedes collection. Pending notice, opt-outs, CI, development builds, and owned runs prevent queuing and delivery. Test endpoints stay local
- **FR-13** One detached sender rechecks consent and expires events after seven days. Ten events or five minutes trigger bounded batches. Batches contain at most 25 events and 32 KB. A separate five-minute delay follows transient failures
- **FR-14** Users can see effective settings, destination, and exact queued data. A confirmed identity reset waits at most 500 ms for the locks and exits with code 75 on timeout. It discards pending events and replaces the ID atomically. Preview changes nothing. Like log clearance, reset removes internal state directly
- **FR-15** A public Cloudflare Worker accepts at most 50 events and 64 KB per request. It checks each event, limits requests before removing IP data, and disables profiling and geolocation. It acknowledges forwarded events only after PostHog Cloud US accepts them. An operator can disable ingestion
- **FR-16** CI checks the Worker and its allowed fields without credentials. Public docs disclose collection, retention rates, processors, transient IP handling, and opt-outs. No one may sell the data or use it to train AI
- **NFR-01** Neither channel adds an external Go dependency. The scrubber uses Go's standard RE2 implementation
- **NFR-02** Logs, reports, queues, commits, and issues exclude secrets, raw inputs, raw outputs, and user paths. They exclude private identifiers except for the real custom provider slug in the private local log. Exports and telemetry replace custom slugs with `custom`
- **NFR-03** Fifty parallel calls preserve complete log lines and unique events under one installation ID. Retries deduplicate events. No event from before a reset leaves afterward
- **NFR-04** Observation preserves both JSON streams byte for byte and leaves exit codes unchanged. Delivery cannot delay exit. Measure the 95th percentile of logging overhead on supported systems. This requirement sets no threshold
- **NFR-05** Schema compatibility, file limits, checks, and signoff hold without Cloudflare credentials. Worker source and its lockfile ship in the source archive

### Acceptance criteria for the planned channels

- **SC1** Logging defaults on even under `DO_NOT_TRACK`, with the rotation, dependency, and output guarantees above
- **SC2** Every core failure has a code or failed doctor checks. Viewing the bundled skill counts once. An agent run with one nested call counts twice
- **SC3** Tests cover shadowed providers, private grants, secret removal, and preservation of diagnostic text
- **SC4** The three log commands follow the core contract and pass verification on Linux and macOS
- **SC5** Telemetry controls, the notice, isolation, and the queue work together. The sender stops within four seconds
- **SC6** The Worker verifies events independently, passes checks without Cloudflare credentials, and matches the public description

## Out of scope

Windows, a background scheduler, a workflow interpreter, and infrastructure reconciliation are outside Nicely's scope.
Nicely runs [on demand](decisions/D075-on-demand-tools.md). A saved record keeps evidence without keeping a process alive.
Providers run with the user's rights. [Grants](decisions/D030-trusted-extensions.md) record consent and provide no sandbox.
The logging initiative excludes free-text error capture and automatic issue publication.

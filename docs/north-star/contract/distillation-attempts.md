# Distillation attempts

This part defines the identity, owned paths, and permissions of one attempt to distill a provider.
The [owned-run contract](owned-runs.md) defines the environment profiles that verification uses.

## Identity and restart

An attempt has a stable ID, an absolute workspace path, one tool identity, and one frozen job selection.
The ID binds its disposable target, build, permission record, evidence, and review history to that workspace.
An attempt ID is distinct from a [command run ID](run-ids.md).

A restart opens the saved attempt by its ID and validates its workspace, tool, selection, and target before effects.
It retains the original ID, grants, evidence, and review counter.
A different tool, selection, or workspace cannot reuse that identity.
A conflict stops the restart without a new build, job, or cleanup.
Missing or unverifiable state blocks resumption instead of adopting files from another attempt.

A parallel attempt always receives a new ID and separate owned paths, even for the same tool and selection.
It cannot reuse another attempt's grants, proof, build, or target.
Changing the selection starts a new attempt.
An explicit permission change is recorded for the same attempt before its next action.
A restart never broadens a grant from the caller's environment or an earlier prompt.

| Event | Identity | Paths and retained state |
|---|---|---|
| Start `attempt-a` for tool `example`, selection `inspect` | New `attempt-a` | New workspace, target, build, and denied grants |
| Restart `attempt-a` with the same bindings | Original `attempt-a` | Original workspace, target, grants, evidence, and review counter |
| Start the same tool and selection in parallel | New `attempt-b` | Separate workspace, target, build, and denied grants |
| Restart `attempt-a` for another tool or selection | Refused | Original state remains unchanged |

## Start or restart an attempt

Run the repository recipe from your checkout.
Prepare the [inventory, selection and saved sources](distillation-records.md#offline-validation) in one input folder.
Set `input` to its absolute path.
For a clear new request without a pin, follow [Initialize from a request](distillation-request.md).
For a previously approved selection, set `pin` to its independently retained SHA-256.
Set `parent` to an existing directory outside other attempts.
The final component of the new workspace must equal the attempt ID.

```sh
workspace="$(cd "$parent" && pwd -P)/jq-first"
just distill init jq --mode new --attempt jq-first --workspace "$workspace" \
  --input "$input" --selection-sha256 "$pin"
just distill init jq --mode restart --attempt jq-first --workspace "$workspace"
```

`new` rejects a registered provider before creating the workspace.
For an existing provider, choose `extend` or `refresh` instead. Each creates a separate attempt.
Initialization saves the approved scope and optional progress. It does not install a provider or contact upstream services.
Restart uses the saved copy. Omit new input and grants.

To record explicit permissions at creation, pass `--grants` with the absolute path of a JSON file.
The following example permits only dependency installation inside the attempt.

```json
{"dependencies": true, "production_read": "", "permanent_install": "", "publication": ""}
```

Each nonempty target string applies only to its named action and exact destination.
Without a grant file, every external permission starts denied.

## Owned workspace and build

Every temporary write belongs to the attempt's workspace, including fixtures, dependencies, binaries, and generated provider files.
Its target is disposable and belongs only to that attempt.
An existing provider directory or registered command is never overwritten by attempt creation.

The scratch environment places `HOME`, `TMPDIR`, binary paths, and XDG config, data, state, and cache folders inside the workspace.
It carries no caller credentials or Nicely configuration.
Its `PATH` resolves the attempt's own `ncly` and provider before any permitted host program.
Host tools use resolved absolute paths without caller provider discovery.
The attempt never installs into a user's regular Nicely paths.

A build record binds the attempt ID and source revision to absolute executable and sidecar paths and their fingerprints.
Sidecars include the manifest, catalogs, and skill of the provider.
Before each job, verification checks the resolved paths and the recorded fingerprints against the actual files.
A missing, exchanged, or modified executable or sidecar stops the job before launch.
A rebuild invalidates earlier build evidence until the new build is verified.

Cleanup uses the recorded exact owned path and validates ownership before removal.
It never discovers cleanup targets through a shared prefix, wildcard, or parent-directory sweep.
An interrupted cleanup retains enough identity to validate the remaining path on restart.
A sibling with the same prefix and the user's regular installation remain unchanged.
An ambiguous path blocks cleanup and reports the path for investigation.

## Independent grants

Each attempt records four independent grants, all denied by default.
Missing `Consent` denies every grant.
A combined legacy `Consent` never implies several grants.
An explicit grant names its action and scope, including the target where applicable.

| Grant | Permitted action | Limits |
|---|---|---|
| Dependency installation | Install missing dependencies without sudo | Attempt-owned disposable paths only |
| Production reads | Free reads of an explicitly approved service without a sandbox | Approved target and published limits only. No writes or billing |
| Permanent installation | Deliver the verified provider to the approved regular installation | Separate delivery action after verification |
| Publication | Publish the verified provider to the approved destination | Separate delivery action after verification |

Each action requires its own grant even when another grant is present.
Neither permanent installation nor publication occurs during verification.
These grants never authorize production writes, paid calls without a sandbox, a key grant, interactive login, or sudo.
Production jobs that write or bill remain blocked under [D081](../decisions/D081-distillation-first-runs.md).

The following table gives the outcome for each consent case.
Scratch actions use fixtures already present and require no external access.

| Action | No consent | Dependency installation only | Production reads only |
|---|---|---|---|
| Build, read, or write inside the owned disposable target | Allowed | Allowed | Allowed |
| Install a missing dependency without sudo into the workspace | Blocked | Allowed | Blocked |
| Read an approved production service without billing or a sandbox | Blocked | Blocked | Allowed |
| Write to production without a sandbox | Blocked | Blocked | Blocked |
| Make a paid call without a sandbox | Blocked | Blocked | Blocked |
| Install permanently into regular user paths | Blocked | Blocked | Blocked |
| Publish the provider | Blocked | Blocked | Blocked |
| Grant a key, complete interactive login, or run sudo | Human only | Human only | Human only |

A permitted action still requires its programs, data, and target checks to pass.
The gate evaluates the effective grant before a download, request, installation, or other effect begins.
A local simulation can prove a gate without authorizing the corresponding real external action.

## Prerequisites and responsible actor

A blocked result identifies the obstacle, the affected action, its fix, and the actor who can clear it.
Program availability and QA data availability are separate checks.
A passing doctor result does not prove that a required model or fixture exists.

| Obstacle | Actor and next action |
|---|---|
| Missing program, dependency grant denied | Human grants installation or supplies the program. The attempt reports the install fix without executing it |
| Missing program, dependency grant allowed | Agent installs without sudo inside the workspace, then checks the resolved program |
| Missing QA model or fixture | Fixture owner supplies the required data. The test stays blocked, without an implicit download or pass |
| Missing key grant, interactive login, or sudo | Human completes the required action through the existing access procedure |
| Unapproved production target | Human grants the specific free read or supplies a sandbox |
| Preferred negative-test target already available | Agent selects and verifies an unavailable disposable target before the test |

A failed prerequisite never becomes a successful job or valid proof.
Checking that an effect happened afterward does not satisfy prevention before the effect.

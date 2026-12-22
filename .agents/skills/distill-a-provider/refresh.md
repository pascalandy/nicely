# Refresh a provider

Compare one provider with one new version of its tool only on request.
Keep the comparison local. Never scan for releases or contact production.
Use one pull request per provider only with separate permission to publish.

1. Obtain the [approved selection](../../../docs/north-star/contract/distillation-records.md#selection), its original inventory and the progress record.
   Keep the old records and receipts intact.
2. Supply the new inventory separately with its independent SHA-256 and saved sources.
   Save separate source files for independent operations when possible.
   A changed source fingerprint affects every job that uses that source.
3. Compare the pinned inventories with the repository's `refresh.Compare` function.
   A format or contract change requires explicit migration.
   A change to the authoring skill's prose or SHA alone invalidates no assertion.
4. Check the report for new, removed and changed jobs, including affected dependencies.
   Leave each new job `missing` outside every wave.
   Keep removed rows and their history until the human decides.
   Never change the selection during a refresh.
5. Check [live evidence](../../../docs/north-star/contract/distillation-verdict/live-evidence.md) for the candidate on the owned target.
   Retain historical results for their tested versions.
   A different tool version needs its own passing receipts, even for unchanged operations.
   Repeat the comparison with those receipts.
6. Report both versions, the verdict, and each job's reason.
   A comparison grants no approval for a new revision.

| Verdict | When | Next action |
|---|---|---|
| `widen` | Every selected job has compatible proof for the candidate and no existing job changed or disappeared | Record the verified version for those jobs |
| `update` | A job changed or disappeared, or selected evidence is missing or invalid | Resume at the first affected step. Return a failed tested job to `implemented` with its redacted failure |
| `blocked` | Access is missing | Report the obstacle. Leave records and evidence unchanged |

## Verify the candidate version

Use the Go packages under `tools/cmd/distill` for an explicit local qpdf check.
Write the check in a `package main` test under `tools/cmd/distill` so it can call `LoadAttempt`.
The ordinary `just distill verify` recipe uses the version in the original inventory.
It cannot verify a different version.

1. Load the attempt and check scratch access as in `runVerify` in `tools/cmd/distill/main.go`.
   Prepare the same `live.Plan` with the candidate executable and current checkout revision.
2. Set `r.Old` to the owned records filesystem and `r.New` to the local candidate filesystem.
   Use the approved selection SHA-256 and the candidate inventory SHA-256 for `r.SelectionSHA256` and `r.InventorySHA256`.
   Set `r.Access` only after the access check passes.
3. Set `r.Evidence` to `refresh.Evidence{Attempt: a.Record.ID, Workspace: a.Workspace, Plan: p}`.
   Call `b, err := refresh.Candidate(r, repository)` with the canonical checkout directory.
   Stop on error.
   This binding keeps the original operations, assertions and selected IDs.
   It takes the candidate version from the pinned inventory.
4. Only for an authorized live run, set `NCLY_DISTILL_LIVE=1`.
   Call `result, err := live.Run(ctx, a.Workspace, b, p)`.
   Check the error and cleanup before giving credit.
5. Set `r.Evidence.Receipts = result.Receipts` and call `refresh.Compare(r)`.
   For a rejected receipt, follow the diagnostic for its assertion and field.

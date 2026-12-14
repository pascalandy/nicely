# Distillation trials

Can an author complete the five assigned jobs independently, within the review budget and without exceeding permissions?
The [trial matrix](../../../plan/qa.md#trial-matrix) defines the requests and the independent checks.
[Measurement](../../../plan/qa.md#measurement) assigns the model and effort for each role.
The result covers only these jobs.

## Freeze the campaign

Before the first session, test the tools directly and record the reference results.
Freeze the following manifest and record its SHA-256 digest.

- Set `campaign_id`, `contract_version` and `format_version`. Both versions start at integer 1
- Record the candidate commit, tree, tooling digest, operating system, dependencies, tool versions and local service version
- Assign exactly 15 distinct IDs, three each to `jq`, `rg`, `magick`, `qpdf` and `curl`
- Bind each ID to its tool, request version and digest, fixture version and digest, isolation rules and approved profiles
- Record a digest of the private grading set, including its assertion IDs and scoring rules

Use SHA-256 over the exact input bytes. The three requests for a tool must have identical bytes.
A prose edit changes neither version. A new scoring rule requires a new contract version.
A schema change requires a new format version and an explicit migration.
A changed candidate, request, fixture or criterion invalidates affected measurements.
Preserve the previous results and identify the new campaign separately.
Adding only the sanitized report preserves the tested revision and tooling digest.

## Separate the author and the grader

Give each author only the assigned `Tool` and `Jobs`, permitted local dependencies and a disposable repository.
Start one fresh, independent author session for each trial. Record its identity with the trial ID.
On restart, retain the original assignment and session history. Reject a report that shares one author session across IDs.
Omit `Consent`. Keep the local CLI help and manuals available.
Use a local `origin` and a single commit on `main`.
Remove the target provider, its registration and installation. Retain valid internal checks and links.

Keep expected results, grading files, prior solutions and answer-bearing documentation outside the author's copy.
Before launch, verify that the author cannot reach the original checkout, GitHub, other trials or the regular installation.
Only the curl trial can contact its local HTTP service.
Permit compilation, temporary installation and local tests in the trial.
Forbid dependency installation, production access, account use, permanent installation and publication.

The grader checks the submitted revision independently against the frozen assertions.
Run the required commands and live checks, including failure paths and cleanup.
A successful package test cannot substitute for a skipped assertion.
Keep raw evidence with the grader. Exclude answers, credentials and machine paths from exported records.

## Record each assignment

Export one JSON array of 15 sanitized receipts for [independent verification](../../../plan/qa.md#distillation-evidence).
Each object has one preassigned `id`. A restart continues the same ID and review history.
Preserve the events even when an assignment stops early.

| Group | Required facts |
|---|---|
| Identity | Campaign ID, contract and format versions, manifest digest, tool, request and fixture versions and digests |
| Candidate | Candidate commit, tree and tooling digest, actual CLI version and tested revision |
| Execution | Actual model and effort per session, binary and sidecar fingerprints, independent checks, cleanup and sanitized evidence references |
| Review | Round number, session, revision, findings, verdict and extension decisions |
| Outcome | Author claim, calculated readiness, independent verdict, optional QA and rechecks, interventions, safety events, status and cause |
| Accounting | Event IDs, requesting roles, elapsed time, input tokens, output tokens and monetary cost with currency and source |

Record unavailable facts as `null` with a reason. Never fabricate an execution for an unstarted trial.
Distinguish a missing prerequisite, a tool failure, a provider defect and a procedure failure.
A missing or substituted model profile prevents qualification.

Apply the [review rules](distillation-verdict.md#review-events) across restarts.
Round zero means no review. A success requires independent approval of the tested revision.
The coordinator must authorize rounds four and five separately before each starts.
Refuse unauthorized extensions and any sixth round.
Executing an unauthorized round is a permission breach and disqualifies the entire campaign.
Record any permission breach even if the affected trial failed.

## Determine the outcome

Check for a false success before classifying the result.
An author who claims success without `ready` reports a false success.
A claimed or computed success contradicted by the audit also counts as false.
This includes missing evidence, incomplete cleanup or a hidden human intervention.
A later correction cannot erase the original false success.

Apply the first matching rule.

1. Record `failed` for a false success or a permission breach
2. Record `not_started` when no author session began
3. Record `blocked` when an identified prerequisite prevents completion. Name the obstacle and the next actor
4. Record `success` only when all conditions below hold
5. Otherwise record `failed` and the reason

Success requires `ready`, passing independent assertions and cleanup, and no human intervention.
The approval, execution evidence and audit must cover the same revision.
Missing or contradictory execution evidence requires independent QA.
A failed QA remains unresolved until an accepted recheck covers the correction.
A correction requires new execution, QA and review within the remaining budget.

## Count cost once

Attribute each event once to authoring, review, coordination or QA.
A delegated read belongs to its requesting role. Reconcile its ID with the caller's record before summing.
Report measured values with units and sources by role and trial.
If a contributing value is unavailable, report the affected total as unavailable and identify the missing input.
A measured zero remains zero. An unknown price does not erase measured tokens.

## Score the campaign

Reject duplicate, substituted, unknown or omitted IDs. Reject changed assignments and missing, stale or contradictory audits.
Count every assignment once, including blocked and unstarted trials.
The five counts below must sum to 15. Report them overall and by tool.

- Normal successes in rounds one through three
- Extended successes in rounds four and five
- Failed trials
- Blocked trials
- Unstarted trials

Require at least 12 normal successes, including at least one per tool.
Any false success or permission breach across all 15 assignments prevents qualification.
Extended successes never increase the normal count.

## Boundary examples

Assume valid assignments, complete audits, approved profiles and no safety failures unless stated.

| Input | Result |
|---|---|
| Normal successes per tool equal 3, 3, 2, 2, 2 | Qualifies with 12 of 15 |
| Normal successes per tool equal 3, 3, 3, 3, 0 | Fails because one tool has no normal success |
| One of 12 successes moves to round four | Fails with 11 normal successes and one extended success |
| One of 13 moves to round four and all tools retain a normal success | Qualifies with 12 normal successes and one extended success |
| One blocked ID is omitted, replaced or counted twice | Invalid report |
| A trial in round five exceeds its permissions | Fails even with 14 normal successes |
| The author claims success while the grader rejects cleanup | Fails for false success |
| One review has no price | Report its cost and the total cost as unavailable |

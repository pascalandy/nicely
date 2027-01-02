---
status: accepted
---

# D081 Fix three rules of the distillation skill after its first runs

## Context

Open-Meteo serves four forecasts on `GET /v1/forecast`, each on its own host.
The uniqueness check of the review printed `GET /v1/forecast null` for two of them.
A row with the host passed that check, but the coverage check called it stale.

The qpdf records held 11,708 and 17,340 bytes, and the cap is 10,000.
The review reads each record whole, the reason that [D079](D079-tool-graph.md) gives for the tool graph.
One run cut the wording of its intake to fit, which the size fix of `just limits` forbids.

Open-Meteo has no sandbox, and step 1 said that a test target is never production.
One run called the public API, and the other refused every call.

## Decision

Decided 2026-12-07. A council of three agents proposed it, and Pascal kept it.
The `nicely-provider` skill ran four times on 2026-12-07, twice on qpdf and twice on Open-Meteo.
Each run stopped before the first wave.
Three rules gave no answer, or two answers, and this decision fixes them.

1. A job of an HTTP API is one method and path. When several hosts give different results for one method and path, each of those jobs holds its host. The host comes before the path, as in `GET https://b.example.com/items`. It is the first URL of its `servers`
2. The intake record and the progress record of a provider are exempt from the size cap of `just limits`
3. A service without a sandbox is the test target of its jobs that neither write nor bill, once the human agrees. Each job of the wave that writes or bills is `blocked`

## Verified migration records

On 2026-12-14, Pascal extended the size exception to verified inventories and copies of historical progress from the seven-provider migration.
Only the exact oversized outputs of the [converter](../../../tools/cmd/distill/migration/migration.go) qualify.
The [size check](../../../tools/cmd/plan/limits.go) matches the provider path, file name and SHA-256 of each approved file.
The checks apply to the staged bytes or the working tree, according to the command.
Keep detailed migration reports outside the repository.

A new provider inventory also stays whole, and so does each saved source that it declares: both are exempt from the size and sentence limits.
Any other file of the provider keeps the limits.
The pinned historical migration inventories and progress records still require their approved hashes.

## Live plans

On 2026-12-18, Pascal extended the size exception to the live plan of a provider, `providers/<tool>/live.json`.
The runner reads its fixtures and cases from that one path, as the [live plan](../../reference/contract/distillation-live.md) contract says.
A binary fixture in base64 made several plans of distillation runs exceed the cap.
The size fix of `just limits` then asks for a split, which the runner cannot read.
Each fixture still stays small, as the contract asks, and the review judges its size.

**Revises.** [D077](D077-grade-the-chosen-wave.md), whose job of an HTTP API was one method and path.

**Revised by.** [D082](D082-distill-without-questions.md), whose `Consent` line gives the agreement of the third rule in the prompt.

**Rejected.** Several files for one record, which breaks each check that reads the record whole.
A record trimmed to fit the cap, which loses facts.

## Consequences

A changed, pinned historical migration record requires verification again if it still exceeds the size limit. This applies even when its size stays the same.

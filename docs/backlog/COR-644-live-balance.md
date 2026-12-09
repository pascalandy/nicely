---
id: COR-644
core: "live balance"
state: "Idea from the CREDIT_EXHAUSTED card. Revisit when a second paid service exposes a free balance endpoint"
---

# COR-644 live balance

`ncly doctor --live` would warn before a paid call fails, when the account of a granted service has little or no credit left.
Today a person learns it from `CREDIT_EXHAUSTED`, after a call is refused.

A status command already receives its keys under `--live=true`, as [Grants](../north-star/contract/grants.md) defines, and `--live` calls free endpoints only, as [ncly doctor](../north-star/core-spec.md#ncly-doctor) requires.
So a provider whose service has a free balance endpoint could report the balance as a check, with a warning under a threshold.

The item must settle:

- Which services expose a balance through a free endpoint. Deepgram documents billing in its console, and no balance endpoint was verified on 2026-12-08
- The threshold of the warning, and whether the person sets it
- The warning code, such as `CREDIT_LOW`, and its hint, which says where to add credit

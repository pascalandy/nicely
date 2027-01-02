---
status: accepted
---

# D048 Describe an extension in a manifest and catalogs beside it

## Context

Help and discovery must not execute code that can hang.

## Decision

Decided 2026-10-10. Keep a static manifest and separate catalogs beside each executable, named by [Extension identity](../../reference/contract/provider-identity.md). The manifest uses catalog IDs, shared command declarations, and declared error codes.

**Rejected.** Literal English or catalog tables in the manifest, executable metadata probes, and a duplicate `languages` key.

[D064](D064-shared-domains.md) revised this rule for shared domains. [D071](D071-tool-named-providers.md) retires that design.

## Consequences

Separate catalogs let translators edit text without command definitions. Catalog files already identify supported languages. Code declarations let core check exits and choose the leading error.

---
status: accepted
---

# D058 Grant a key to an extension at its path, and let the extension answer what it lacks

## Context

The discovered path survives Homebrew upgrades but distinguishes a shadowing executable. Hashes and resolved link targets change on upgrades. Only the extension knows whether this invocation needs a declared key.

## Decision

Decided 2026-10-14. Bind grants to service, extension slug, and discovery path without resolving symlinks.
[Extension identity](../../reference/contract/provider-identity.md) defines the slug and preserves existing JSON field names. [Grants](../../reference/contract/grants.md) and [ncly auth](../../reference/core-spec.md#ncly-auth) own consent, revocation, storage, and `NCLY_MISSING_KEYS`.

**Rejected.** Startup prompts may request unused keys; prompts after refusal may repeat effects. Login with piped input cannot obtain grant consent. Config-based grants need an editor prematurely. `--force` never replaces a human grant.

[D064](D064-shared-domains.md) revised this rule for shared domains. [D071](D071-tool-named-providers.md) retires that design.

## Consequences

Missing-key codes distinguish absent consent from absent credentials.

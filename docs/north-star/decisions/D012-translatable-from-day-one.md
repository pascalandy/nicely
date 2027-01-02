---
status: accepted
---

# D012 Make every word of core translatable from day one

## Context

Early translation avoids revisiting every string and format.

## Decision

Decided 2026-10-05. Core uses go-i18n catalogs with descriptions. Extensions own their catalogs. English is the only language that Nicely ships, as [D086](D086-translate-the-docs.md) says. The package comment of [sdk/i18n](../../../sdk/i18n/i18n.go) owns catalog use, and [the scenario rules](../../../testdata/script/README.md) own pseudo-locale scenarios from M00.

A catalog test compares entries with `en`. Today it requires `one` beside `other` when `other` reads `Count` or `N`.

**Rejected.** A string-literal check alone cannot prove layout.

## Consequences

A pseudo-locale exposes missing strings and truncated layouts.

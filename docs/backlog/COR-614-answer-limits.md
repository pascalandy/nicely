---
id: COR-614
core: "Answer limits"
state: "Idea. Revisit when a tap carries a provider that does not use the Go SDK"
---

# COR-614 Answer limits

The answer check bounds the size of a held answer, the size of a held stderr line, and its JSON depth. It rejects invalid UTF-8 and duplicate keys, then stops the provider and answers `RUNTIME`. A provider built on the SDK cannot produce these answers.

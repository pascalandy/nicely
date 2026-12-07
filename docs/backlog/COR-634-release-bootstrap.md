---
id: COR-634
core: "release bootstrap"
state: "Idea from D078. Revisit when a user without Go first asks for a first-party provider"
---

# COR-634 release bootstrap

The release archive would ship the first-party providers beside `ncly`, such as `agent` and `transcript`.
One line, without sudo, would then install `ncly` and those providers under the home folder of the user.

Today, the archive holds `ncly` and its completions.
A first-party provider installs from a checkout with Go and `just`, as `scripts/install.sh` does.
So an end user on a new machine cannot get a provider without a toolchain.

[D078](../north-star/decisions/D078-install-with-consent.md) asks that the end user never sees a setup step.
[COR-632](COR-632-provider-graph.md) holds the bootstrap of the foundational providers, which this one would not replace.

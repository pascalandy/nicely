---
id: COR-641
core: "linux one-command install"
state: "Idea from the README rework of 2026-12-08. Revisit when a Linux user asks for it, or with the next change to the release archives"
---

# COR-641 linux one-command install

A Linux user would install `ncly` with one command, as `brew install pascalandy/tap/ncly` does on macOS.

Today, [Install](../installation.md#install) asks a Linux user to download the archive `ncly_<version>_linux_<arch>` from the releases page.
The user extracts it, then runs four `install` commands for the binary and its completions.
`.goreleaser.yaml` builds these archives.

The command could be a Homebrew formula on Linux, a package of a distribution, or a script of the release.
A script would need a checksum check, because it runs code from the network.
The choice needs a decision under [D078](../north-star/decisions/D078-install-with-consent.md), which keeps sudo with the human.

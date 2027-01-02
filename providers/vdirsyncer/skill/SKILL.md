---
name: vdirsyncer
description: Inspect and synchronize local calendar or contact folders and their collection metadata.
---

# vdirsyncer

Use vdirsyncer 0.21.0 for a local pair. No account, payment or server is needed.
Prepare a folder named `pair` with two folders, `left` and `right`. Either can be empty.
Use one UTF-8 item per file, all `.ics` or all `.vcf`, with balanced components. Empty pairs default to `.ics`.
For sync, use uppercase `UID` with a nonempty value. Keep its name, parameters and colon together on the first line.
Keep only items and optional UTF-8 `displayname`, `color` and `description` files in each side.
Use the optional `status` folder only from a trusted previous result; malformed status JSON and invalid SQLite headers are refused.
A symlink to the pair root resolves to its target. Symlinks inside the pair and custom configs are refused.

- Inspect the generated filesystem config with `ncly vdirsyncer showconfig pair`
- List both sides and save the collection cache with `ncly vdirsyncer discover pair found --dry-run`
- Sync items in both directions with `ncly vdirsyncer sync pair synced --dry-run`
- Sync collection metadata separately with `ncly vdirsyncer metasync pair named --dry-run`

Run `ncly describe vdirsyncer <command> --json` (for example `ncly describe vdirsyncer sync --json`) for arguments, flags, and result schemas. Declared provider error codes live in `manifest.toml`.

Remove `--dry-run` after checking the plan. Each write refreshes discovery and publishes a new folder outside the input.
Keep both sides and status together for the next call. Review the copies before adopting changes, including propagated deletions.
The tool may assign a random filename to an unsafe UID. No conflict winner is configured: conflicting item or metadata changes fail with `VDIRSYNCER_CONFLICT` without publishing output.
A dry run checks layout, status JSON and SQLite header structure, and destination only. It cannot predict conflicts, full SQLite table integrity, or every calendar field.

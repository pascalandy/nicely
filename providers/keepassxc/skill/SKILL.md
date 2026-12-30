---
name: keepassxc
description: Manage a local KeePassXC database, change entries and attachments, generate passwords or estimate their entropy.
---

# KeePassXC

No account or payment is needed. Supply a private single-line password file. Never put a password in an argument.
Treat exports, generated credentials and entry attributes as secrets. Keep them out of logs and conversations.
Run `ncly describe keepassxc <command> --json` to inspect flags and result schemas for a command.

- Use `db-create` for an empty database, `db-info` for counts and settings, or `db-edit` to change its password
- Use `ls` to browse, `search` to find an entry and `show` for one attribute, including protected values
- Use `show-totp` for the current code or `show-attachments` for the file list
- Use `add` for a generated password, `edit` to rename, `mv` to move and `rm` to remove an entry
- Use `mkdir` and `rmdir` to add and remove groups
- Use `attachment-import`, `attachment-export` and `attachment-rm` to add, save or remove a file
- Use `merge-preview` before `merge`. Both databases must use the same password
- Use `export-xml` for `import`, `export-csv` for tables and `export-html` for a readable copy
- Use `generate` for a password, `diceware` for five words or `estimate` for the entropy of the password file

Dry-run writes first. Each change produces a new database. Keep the original until you verify the new copy.

Databases that require a key file are unsupported. Password files hold one UTF-8 line of up to 4096 bytes.
With recycling enabled, `rm` and `rmdir` move items to the Recycle Bin. A second `rm` there deletes the entry permanently.
`merge` can bring back an item that one of the two copies deleted for good. Run `ls` on the result.
When two items have the same path, such as in the Recycle Bin, a command takes the first one. `ls` shows both.
Old passwords and attachments can remain in entry history. CSV and HTML omit attachments.
Keep the encrypted database if XML lacks attachment data. Save nonempty attachments individually with `attachment-export`.
KeePassXC 2.8.0 leaves the attachments out of the XML of a KDBX 4 database, the usual format. `export-xml` then refuses. Save them one by one with `attachment-export`.

A bare title selects the first match in tree order. Use a full path for a nested entry. A leading slash anchors the path at the root.
Use the complete path when a title contains a slash. `show-totp` also reads Steam codes.

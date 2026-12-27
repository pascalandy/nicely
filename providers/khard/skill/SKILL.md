---
name: khard
description: Search local contacts, find birthdays and addresses, inspect vCards, and create or copy contacts.
---

# Khard

Use a trusted local khard configuration for reports. Relative address book paths start at the working directory.

- Use `ncly khard addressbooks` to see book names and `ncly khard list` to search contacts
- Use `ncly khard filename` to locate cards and `ncly khard birthdays` for calendar order
- Use `ncly khard email`, `ncly khard phone` or `ncly khard postaddress` for contact information
- Read `found` for matches. Keep `text` intact because names can contain tabs and line breaks
- Use `ncly khard show` for one vCard, `ncly khard pretty` for details and `ncly khard yaml` for an editable template
- Use `ncly khard template` for blank YAML and `ncly khard new` to turn filled YAML into a vCard
- Use `ncly khard copy` for a fresh identifier or `ncly khard export` to preserve the original identifier

Run writes with `--dry-run` first. After a lost response, inspect the destination before repeating a write.

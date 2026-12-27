---
name: file
description: Identify local files, inspect compressed data or check SHA-256 sums.
---

# File inspection

Use file 5.41+ and GNU sha256sum 9.12+. On macOS put Homebrew coreutils
libexec/gnubin ahead of the Darwin utilities on PATH.
Use only trusted compressed files with inside. Its -S option permits the
fork needed by -z and disables the syscall sandbox for this command.
file -z samples a prefix. For gzip, bzip2 and XZ signatures, inside first tests
the full stream with gzip 1.15+, bzip2 1.0.8+ or xz 5.8.5+. Damaged streams
return FILE_INPUT. Other formats have no integrity guarantee. ZIP may use gzip.
Use trusted checksum lists only. Entries can name paths outside the current
directory. A mismatch returns FILE_MISMATCH. Unknown extensions appear as
??? and unknown Apple codes as UNKNUNKN.

- Use `ncly file identify sample` to describe a file by its contents
- Use `ncly file mime sample` to read the MIME type
- Use `ncly file encoding sample` to read the character encoding
- Use `ncly file extensions sample` to list likely filename extensions
- Use `ncly file inside sample.gz` to inspect trusted compressed data with the file syscall sandbox disabled
- Use `ncly file apple sample` to read Apple creator and type codes
- Use `ncly file sum sample` to compute a SHA-256 digest
- Use `ncly file check sums` to verify a trusted SHA-256 list against files in the current directory

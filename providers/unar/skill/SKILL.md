---
name: unar
description: Extract files from trusted local archives, read member bytes or find an encoding for legacy filenames.
---

# unar

Use `ncly unar extract notes.zip out --dry-run` to unpack privately and count the files that would be written. Repeat without the dry run to publish. Only use archives you trust. The tool expands nested archives by default. Use `--no-recursion` to stop at the outer layer. Links and special files are refused. Empty directories are omitted. If publication fails, earlier files can remain.

Existing files stay in place by default. Use `--rename` to keep both versions or `--overwrite` to replace regular files. Confirm each replacement or pass `--force` with `--overwrite`. Before unpacking a plain or gzip-compressed TAR, the provider refuses extended PAX paths because unar can change their names. This check does not cover other compression formats. With `--no-recursion`, extracting a gzip file leaves the inner TAR packed. Repeat `--entry a.txt` for selected members or add `--index` for numerical indexes. Use `--directory` for a containing folder and `--copy-time` for its timestamp. Choose `--forks skip` to discard resource forks.

Use `ncly unar encodings` to choose a filename encoding for `--encoding`. For protected archives supply `--password-file` and optionally `--password-encoding`. The upstream program receives the password in its process arguments. Only use it where other users cannot inspect those arguments.

Use `ncly unar read notes.zip --entry a.txt` for small files. Text mode writes raw bytes, JSON returns base64. Multiple matches are concatenated. An empty stream is indistinguishable from a missing member and is refused. Use extract for large or empty files.

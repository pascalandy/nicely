# Print the documentation inventory, startup budget, and doc-truth status
[group('checks')]
docs-audit:
    @go -C tools run ./cmd/plan audit "{{ justfile_directory() }}"

# List the translated pages that no longer follow their English page, or mark pages as updated with --stamp
[group('checks')]
[positional-arguments]
translations *args:
    @exec go -C tools run ./cmd/plan translations "{{ justfile_directory() }}" "$@"

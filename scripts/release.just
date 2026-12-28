# The release recipes of the justfile, which imports this file.

# Build and inspect a local release without publishing
[group('checks')]
release-check version:
    bash scripts/release-check.sh {{ quote(version) }}

# Write one version's GitHub release notes from the previous tag to HEAD
[group('release')]
[positional-arguments]
changelog version previous="":
    @exec bash scripts/changelog.sh "$@"

# Check a published release and the formula of the Homebrew tap, without changing either
[group('checks')]
release-verify version:
    bash scripts/release-verify.sh {{ quote(version) }}

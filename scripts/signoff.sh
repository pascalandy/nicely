#!/usr/bin/env bash
# Run the shared isolated-checkout signoff program. scripts/signoff-test.sh proves it.
set -Eeuo pipefail
# Certification uses the repository base, regardless of a caller's measurement override.
unset NCLY_CHECK_BASE
root="$(cd "${BASH_SOURCE[0]%/*}/.." && pwd -P)"
cd "$root"
bin="$(go tool -n github.com/pascalandy/nicely/sdk/providerrepo/cmd/providerrepo)"
exec "${bin}" signoff

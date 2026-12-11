#!/usr/bin/env bash
# Build the repository checker with Go's caches, then preserve its exit code.
set -Eeuo pipefail

fct_main() {
	local root scratch git_variable
	root="$(cd "${BASH_SOURCE[0]%/*}/.." && pwd -P)"
	scratch="$(mktemp -d "${TMPDIR:-/tmp}/ncly-check-command.XXXXXXXX")"
	readonly NCLY_CHECK_COMMAND_SCRATCH="${scratch}"
	trap 'rm -rf "${NCLY_CHECK_COMMAND_SCRATCH}"' EXIT
	while IFS= read -r git_variable; do unset "${git_variable}"; done < <(git rev-parse --local-env-vars)
	go -C "${root}/tools" build -o "${scratch}/check" ./cmd/check
	"${scratch}/check" --root "${root}" "$@"
}

fct_main "$@"
exit 0

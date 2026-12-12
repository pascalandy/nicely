#!/usr/bin/env bash
# Resolve the repository checker with Go's tool cache, then preserve its exit code.
set -Eeuo pipefail

fct_main() {
	local root checker git_variable
	root="$(cd "${BASH_SOURCE[0]%/*}/.." && pwd -P)"
	while IFS= read -r git_variable; do unset "${git_variable}"; done < <(git rev-parse --local-env-vars)
	checker="$(go -C "${root}/tools" tool -n github.com/pascalandy/nicely/tools/cmd/check)"
	exec "${checker}" --root "${root}" "$@"
}

fct_main "$@"
exit 0

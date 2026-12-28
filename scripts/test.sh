#!/usr/bin/env bash
# test.sh runs the tests of just test, whole or by part. Each package runs in one part:
#
#   test.sh go [go test flags]      the root module outside race, and the standalone fixture repositories
#   test.sh race [go test flags]    sdk, internal, and the others whose code starts goroutines, under the race detector
#   test.sh kit [go test flags]     sdk/providertest alone, under the race detector
#   test.sh tools [go test flags]   the tools module outside race
#   test.sh shell                   the tests of the scripts
#   test.sh all [go test flags]     every part above
#   test.sh packages race           prints the packages of race, for the affected tier of just check
#
# The flags come after the packages, because -args ends the list of packages.
# It runs on macOS and Linux, with bash 3.2.
# shellcheck disable=SC2329 # fct_main calls each part by its name
set -Eeuo pipefail

# test-parts-test.sh requires each part here, and its recipe in check.sh.
parts=(go race kit tools shell)

# ./... skips testdata/, so the Go fixture providers are named.
root_all=(./... ./testdata/providers/...)
root_race=(./sdk/... ./internal/... ./providers/mpv/... ./providers/transcript/...)
# The parallel cases of the kit load every core, and tests with a limit of seconds time out beside them.
root_kit=(./sdk/providertest)
tools_all=(./cmd/...)
tools_race=(./cmd/check)

# fct_outside <module folder> <all> <part> sets packages to the packages of all that the part leaves out.
fct_outside() {
	local all inside package
	# The patterns hold no space. A failed go list ends the script, because its status is the assignment's.
	# shellcheck disable=SC2086
	all="$(go -C "${1}" list ${2})"
	# shellcheck disable=SC2086
	inside="$(go -C "${1}" list ${3})"
	# A folder without a Go file gives an empty list and no error.
	if [[ -z "${all}" || -z "${inside}" ]]; then
		echo "test.sh: go list finds no package of ${1} for a part" >&2
		exit 1
	fi
	packages=()
	while IFS= read -r package; do
		grep -qxF -- "${package}" <<<"${inside}" || packages+=("${package}")
	done <<<"${all}"
	if [[ "${#packages[@]}" == 0 ]]; then
		echo "test.sh: no package of ${1} is left outside the part" >&2
		exit 1
	fi
}

fct_go() {
	local dir packages
	# On macOS, competing process launches can exhaust the startup budget
	# of cancellation scenarios before their workers write a marker.
	if [[ "${OSTYPE}" == darwin* ]]; then
		set -- -p=2 "$@"
	fi
	fct_outside . "${root_all[*]}" "${root_race[*]}"
	go test "${packages[@]}" "$@"
	# Their test kit builds ncly, whose source the test cache of the fixture never rechecks.
	for dir in testdata/providers/standalone testdata/providers/standalone-named; do
		go -C "${dir}" test -count=1 ./... "$@"
	done
}

fct_race() {
	local packages
	fct_outside . "${root_race[*]}" "${root_kit[*]}"
	go test -race "${packages[@]}" "$@"
	go -C tools test -race -count=1 "${tools_race[@]}" "$@"
}

fct_kit() {
	# Each parallel kit case builds and runs a separate Go project.
	if [[ "${OSTYPE}" == darwin* ]]; then
		set -- -parallel=2 "$@"
	fi
	go test -race "${root_kit[@]}" "$@"
}

fct_tools() {
	local packages
	fct_outside tools "${tools_all[*]}" "${tools_race[*]}"
	# Tools tests read files outside their module and run uncached.
	go -C tools test -count=1 "${packages[@]}" "$@"
}

fct_shell() {
	local name
	bash scripts/test-hook-env.sh
	for name in test-parts release-check release-verify check-layers signoff check check-proof check-jobs preflight scenario install fleet-apply; do
		bash "scripts/${name}-test.sh"
	done
}

fct_usage() {
	echo "usage: test.sh go|race|kit|tools|shell|all [go test flags], or test.sh packages race" >&2
	exit 2
}

fct_main() {
	local part="${1:-}" git_variable
	cd "${BASH_SOURCE[0]%/*}/.."
	# A hook or a caller can export GIT_DIR. Fixture commits must see a normal repository.
	while IFS= read -r git_variable; do unset "${git_variable}"; done < <(git rev-parse --local-env-vars)
	if [[ "${NCLY_AUDIT_READERS:-}" == 1 && "${part}" =~ ^(go|race|kit|tools)$ ]]; then
		unset NCLY_AUDIT_READERS
		NCLY_TEST_LOGS="$(mktemp -d "${TMPDIR:-/tmp}/nicely-reads.XXXXXXXX")"
		export NCLY_TEST_LOGS NCLY_TEST_READER="${PWD}/scripts/test-reader.sh"
		trap 'rm -rf "${NCLY_TEST_LOGS}"' EXIT
		shift
		# Go splits -exec on quotes. Keep the checkout path outside that argument.
		"fct_${part}" "-exec=bash -c 'exec bash \"\$NCLY_TEST_READER\" \"\$@\"' _" "$@"
		go -C tools tool github.com/pascalandy/nicely/tools/cmd/check audit-readers "${PWD}" "${NCLY_TEST_LOGS}"
		return
	fi
	case "${part}" in
	go | race | kit | tools | shell)
		shift
		"fct_${part}" "$@"
		;;
	all)
		shift
		for part in "${parts[@]}"; do "fct_${part}" "$@"; done
		;;
	packages)
		[[ "${2:-}" == race && $# == 2 ]] || fct_usage
		go list "${root_race[@]}"
		go -C tools list "${tools_race[@]}"
		;;
	*)
		fct_usage
		;;
	esac
}

fct_main "$@"
exit 0

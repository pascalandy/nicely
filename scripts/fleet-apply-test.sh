#!/usr/bin/env bash
# fleet-apply-test.sh proves just fleet-apply for just test: a new commit installs ncly and records
# that commit, the same commit installs nothing, and another recorded commit installs again. A ncly
# from Homebrew alone stays, and a build beside it is kept current. A higher release in the tap
# upgrades that ncly, and no other case runs brew upgrade. Stubs stand for brew, for the curl that
# reads the formula of the tap, and for the release tags of git. fleet-apply-test-stubs.sh holds
# those stubs, and fleet-apply-test-brew.sh holds the cases of a ncly from Homebrew alone. It runs
# on macOS and Linux, with bash 3.2.
set -Eeuo pipefail
trap 'printf "%s: line %s failed: %s\n" "${BASH_SOURCE[0]##*/}" "${LINENO}" "${BASH_COMMAND}" >&2' ERR

root=""
status=0
test_case="setup"

# shellcheck source=scripts/fleet-apply-test-stubs.sh
source "${BASH_SOURCE[0]%/*}/fleet-apply-test-stubs.sh"
# shellcheck source=scripts/fleet-apply-test-brew.sh
source "${BASH_SOURCE[0]%/*}/fleet-apply-test-brew.sh"

# shellcheck disable=SC2317,SC2329
fct_cleanup() {
	if [[ -n "${root}" ]]; then
		rm -rf "${root}"
	fi
}

fct_fail() {
	printf 'fleet-apply-test: %s: %s\n' "${test_case}" "$*" >&2
	exit 1
}

# fct_run <case> runs just fleet-apply under the folders of the test, and keeps its exit code.
fct_run() {
	status=0
	test_case="${1}"
	XDG_BIN_HOME="${root}/bin" XDG_DATA_HOME="${root}/data" XDG_STATE_HOME="${root}/state" \
		PATH="${root}/stub:${PATH}" just --justfile "${repo_root}/justfile" --working-directory "${repo_root}" fleet-apply >"${root}/output" 2>&1 </dev/null || status=$?
}

# fct_apply <case> <expected last line> requires a run that succeeds and ends with that line.
fct_apply() {
	local last
	fct_run "${1}"
	if [[ "${status}" != 0 ]]; then
		cat "${root}/output" >&2
		fct_fail "just fleet-apply exited ${status}"
	fi
	last="$(tail -n 1 "${root}/output")"
	[[ "${last}" == "${2}" ]] || fct_fail "the last line is \"${last}\", not \"${2}\""
}

fct_main() {
	local head marker
	repo_root="$(cd "${BASH_SOURCE[0]%/*}/.." && pwd -P)"
	head="$(git -C "${repo_root}" rev-parse HEAD)"
	root="$(mktemp -d "${TMPDIR:-/tmp}/ncly-fleet-apply-test.XXXXXXXX")"
	trap fct_cleanup EXIT
	marker="${root}/state/nicely/installed-commit"
	mkdir -p "${root}/stub" "${root}/brew/bin"
	fct_stubs

	# A machine with no install gets ncly, its providers, and the record of the commit.
	fct_apply "first install" "installed ${head:0:8}"
	"${root}/bin/ncly" --version >/dev/null || fct_fail "the installed ncly does not run"
	[[ -x "${root}/data/nicely/extensions/ncly-agent" ]] || fct_fail "the install wrote no ncly-agent"
	[[ "$(<"${marker}")" == "${head}" ]] || fct_fail "the record holds $(<"${marker}"), not ${head}"

	# The same commit installs nothing, so the removed binary stays removed.
	rm "${root}/bin/ncly"
	fct_apply "same commit" "already installed ${head:0:8}"
	[[ ! -e "${root}/bin/ncly" ]] || fct_fail "the same commit installed ncly again"

	# Another recorded commit installs this one.
	printf '%s\n' 0000000000000000000000000000000000000000 >"${marker}"
	fct_apply "new commit" "installed ${head:0:8}"
	[[ -x "${root}/bin/ncly" ]] || fct_fail "the new commit installed no ncly"
	[[ "$(<"${marker}")" == "${head}" ]] || fct_fail "the record holds $(<"${marker}"), not ${head}"

	# A build beside a ncly from Homebrew is kept current, and that ncly stays as it is.
	fct_brewed v9.9.0 v9.10.0
	printf '%s\n' 0000000000000000000000000000000000000000 >"${marker}"
	fct_apply "build beside Homebrew" "installed ${head:0:8}"
	fct_reads 0
	fct_upgrades 0

	fct_brew_cases "${head}"
}

fct_main "$@"

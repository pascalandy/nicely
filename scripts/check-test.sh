#!/usr/bin/env bash
# Prove the exhaustive shell loop for just test: by default it runs the checks
# in order and stops at the first failure with its code, and with --keep-going
# it runs every check, then sums up each exit code. A python3 older than
# transcript.py needs stops it before any check. It runs on macOS and Linux,
# with bash 3.2.
#
# The caller's justfile is a copy of the real one, where each check that
# scripts/check.sh runs is a stub. A stub writes its name and arguments to the
# log, then exits with the code in code-<name>, 0 by default. A stub python3
# answers the version probe. See #357 and #380.
set -Eeuo pipefail
trap 'printf "%s: line %s failed: %s\n" "${BASH_SOURCE[0]##*/}" "${LINENO}" "${BASH_COMMAND}" >&2' ERR

CHECK_TEST_ROOT=""
test_case="setup"

# shellcheck disable=SC2317,SC2329
fct_cleanup() {
	if [[ -n "${CHECK_TEST_ROOT}" ]]; then
		rm -rf "${CHECK_TEST_ROOT}"
	fi
}

fct_fail() {
	printf 'check-test: %s: %s\n' "${test_case}" "$*" >&2
	exit 1
}

fct_setup() {
	# shellcheck disable=SC2034 # check.sh's checks assignment expands base through eval below.
	local repo_root line check name base=origin/main
	local -a checks=()
	repo_root="$(cd "${BASH_SOURCE[0]%/*}/.." && pwd -P)"
	root="$(mktemp -d "${TMPDIR:-/tmp}/ncly-check-test.XXXXXXXX")"
	CHECK_TEST_ROOT="${root}"
	mkdir -p "${root}/caller/scripts" "${root}/caller/providers/transcript/python" "${root}/bin"
	export NCLY_CHECK_TEST="${root}"
	cp "${repo_root}/justfile" "${root}/caller/justfile"
	cp "${repo_root}/scripts/check.sh" "${root}/caller/scripts/check.sh"
	cp "${repo_root}/providers/transcript/python/transcript.py" "${root}/caller/providers/transcript/python/transcript.py"
	fct_python 'echo 3.12.7'
	export PATH="${root}/bin:${PATH}"
	# The list of checks comes from check.sh itself, so a new check needs no change here.
	line="$(grep '^checks=(' "${repo_root}/scripts/check.sh")"
	eval "${line}"
	[[ ${#checks[@]} -gt 0 ]] || fct_fail "check.sh lists no checks"
	printf '\nset allow-duplicate-recipes\n' >>"${root}/caller/justfile"
	# Exercise the exhaustive loop without package discovery, which the command fixtures own.
	cat >>"${root}/caller/justfile" <<'JUST'

[positional-arguments]
check-full *flags:
    @exec bash scripts/check.sh "$@"
JUST
	for check in "${checks[@]}"; do
		name="${check%% *}"
		# shellcheck disable=SC2016 # the stub recipe expands these
		printf '\n[positional-arguments]\n%s *args:\n    @echo "%s${*:+ $*}" >>"${NCLY_CHECK_TEST}/log"; exit "$(cat "${NCLY_CHECK_TEST}/code-%s" 2>/dev/null || echo 0)"\n' \
			"${name}" "${name}" "${name}" >>"${root}/caller/justfile"
	done
	printf '%s\n' "${checks[@]}" >"${root}/log.all"
}

# fct_commit <path>... writes each path, then commits them in the caller.
fct_commit() {
	local path
	for path in "$@"; do
		mkdir -p "$(dirname "${root}/caller/${path}")"
		echo "${RANDOM}" >>"${root}/caller/${path}"
	done
	git -C "${root}/caller" add -A
	git -C "${root}/caller" -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false commit -q -m change
}

# fct_docs_case <name> <expected log> <path>... commits the paths on a fresh
# origin/main, runs just check-full, and requires the expected log.
fct_docs_case() {
	test_case="${1}"
	local expected="${2}"
	shift 2
	git -C "${root}/caller" update-ref refs/remotes/origin/main HEAD
	fct_commit "$@"
	fct_run 0
	cmp -s "${root}/${expected}" "${root}/log" || {
		diff "${root}/${expected}" "${root}/log" >&2 || true
		fct_fail "ran other checks"
	}
}

# fct_python <script> makes the stub python3 run the script.
fct_python() {
	printf '#!/bin/sh\n%s\n' "${1}" >"${root}/bin/python3"
	chmod 755 "${root}/bin/python3"
}

# fct_run <expected exit> <just check-full arguments>... runs just check-full in the caller.
fct_run() {
	local expected="${1}" status=0
	shift
	: >"${root}/log"
	(cd "${root}/caller" && just check-full "$@") >"${root}/output" 2>&1 </dev/null || status=$?
	if [[ "${status}" != "${expected}" ]]; then
		cat "${root}/output" >&2
		fct_fail "just check-full $* exited ${status}, not ${expected}"
	fi
}

# fct_log <lines of log.all> requires the log to hold the first lines of log.all.
fct_log() {
	# BSD head refuses -n 0, so awk takes the first lines.
	awk -v n="${1}" 'NR <= n' "${root}/log.all" >"${root}/log.expected"
	if ! cmp -s "${root}/log.expected" "${root}/log"; then
		diff "${root}/log.expected" "${root}/log" >&2 || true
		fct_fail "ran other checks"
	fi
}

fct_said() {
	grep -F -q -- "${1}" "${root}/output" || {
		cat "${root}/output" >&2
		fct_fail "the output lacks: ${1}"
	}
}

fct_main() {
	local all position
	trap fct_cleanup EXIT
	fct_setup
	all="$(wc -l <"${root}/log.all" | tr -d ' ')"
	position="$(grep -n '^test-go$' "${root}/log.all" | cut -d: -f1)"

	test_case="every check passes"
	fct_run 0
	fct_log "${all}"
	grep -q '^limits --base origin/main$' "${root}/log" || fct_fail "limits lost its arguments"
	test_case="explicit comparison base"
	fct_run 0 --base HEAD
	grep -qx 'limits --base HEAD' "${root}/log" || fct_fail "limits lost the explicit base"

	test_case="test fails"
	echo 3 >"${root}/code-test-go"
	fct_run 3
	fct_log "${position}"

	test_case="test and gitleaks fail, with --keep-going"
	echo 1 >"${root}/code-gitleaks"
	fct_run 1 --keep-going
	fct_log "${all}"
	fct_said "test-go          exit 3"
	fct_said "gitleaks         exit 1"
	fct_said "fmt-check        exit 0"
	fct_said "2 of ${all} checks failed"

	test_case="every check passes, with --keep-going"
	rm -f "${root}/code-test-go" "${root}/code-gitleaks"
	fct_run 0 --keep-going
	fct_log "${all}"
	fct_said "every check passed"

	test_case="JUST_NO_DEPS skips no check"
	(
		export JUST_NO_DEPS=true
		fct_run 0
	)
	fct_log "${all}"

	test_case="unknown flag"
	fct_run 2 --keep-goin
	fct_log 0
	fct_said "usage: just check-full [--keep-going]"

	test_case="python3 too old, with --keep-going"
	fct_python 'echo 3.9.6; exit 1'
	fct_run 1 --keep-going
	fct_log 0
	fct_said "just check-full: python3 3.9.6 at ${root}/bin/python3: Python 3.12 or later required"
	fct_said "hint: run under uv: uv run --no-project --python 3.12 just check-full --keep-going"

	fct_python 'echo 3.12.7'
	git -C "${root}/caller" init -q
	fct_commit README.md
	fct_docs_case "docs alone still run every full check" log.all docs/a.md docs/north-star/vision.md
	fct_docs_case "a commit of docs and code runs every check" log.all docs/a.md main.go
	fct_docs_case "a commit of a docs file that is not Markdown runs every check" log.all docs/graph.toml
	fct_docs_case "a commit of a contract doc runs every check" log.all docs/north-star/contract/codes.md
	fct_docs_case "a commit of the core spec runs every check" log.all docs/north-star/core-spec.md
	fct_docs_case "plan Markdown and graph JSON still run every full check" log.all plan/01-project.md plan/waves/W26-local-logging-foundation.graph.json
	fct_docs_case "a commit of a docs JSON file runs every check" log.all docs/data.json
	fct_docs_case "a commit of a non-doc plan file runs every check" log.all plan/script.sh
	test_case="a commit of docs alone with a dirty tree runs every check"
	git -C "${root}/caller" update-ref refs/remotes/origin/main HEAD
	fct_commit docs/b.md
	echo dirty >>"${root}/caller/main.go"
	fct_run 0
	fct_log "${all}"
	printf 'just check-full stops at the first failure with its code, --keep-going runs every check, then sums them up, an old python3 stops both first, and docs still run every full check\n'
}

fct_main
exit 0

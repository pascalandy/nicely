#!/usr/bin/env bash
# check-proof-test.sh proves that check-proof.sh reuses a run only on a positive proof
# of the same commit, in the needed tier. Each other answer must run the checks.
set -Eeuo pipefail
trap 'printf "%s: line %s failed: %s\n" "${BASH_SOURCE[0]##*/}" "${LINENO}" "${BASH_COMMAND}" >&2' ERR

sha=1111111111111111111111111111111111111111
readonly sha

# fct_run prints one run of the API: its ID, status, conclusion, and pull request.
fct_run() {
	jq -nc --argjson id "${1}" --arg status "${2}" --arg conclusion "${3}" --argjson pull "${4:-7}" --arg sha "${5:-${sha}}" \
		'{id: $id, run_number: $id, head_sha: $sha, status: $status, conclusion: $conclusion, pull_requests: [{number: $pull}]}'
}

# fct_runs writes the list of runs that the fake gh answers.
fct_runs() {
	printf '%s\n' "$@" | jq -s '{total_count: length, workflow_runs: .}' >"${test_root}/api/runs"
}

# fct_job writes the job of a run: its ID, the conclusion of the job, then the name
# and the conclusion of its last step.
fct_job() {
	jq -nc --arg job "${2}" --arg step "${3}" --arg conclusion "${4:-success}" \
		'{jobs: [{name: "check", conclusion: $job, steps: [{name: "Check out", conclusion: "success"}, {name: $step, conclusion: $conclusion}]}]}' \
		>"${test_root}/api/${1}"
}

# fct_expect runs check-proof.sh with the arguments after the wanted answer and its reason.
fct_expect() {
	local want="${1}" reason="${2}" got
	shift 2
	got="$(bash "${script}" "$@" 2>/dev/null)"
	if [[ "${got}" != "reuse=${want}"$'\n'"reason="*"${reason}"* ]]; then
		printf 'check-proof.sh %s: got %q, want reuse=%s with "%s"\n' "$*" "${got}" "${want}" "${reason}" >&2
		exit 1
	fi
}

fct_main() {
	local script test_root
	script="$(cd "${BASH_SOURCE[0]%/*}" && pwd -P)/check-proof.sh"
	test_root="$(mktemp -d "${TMPDIR:-/tmp}/ncly-check-proof-test.XXXXXXXX")"
	readonly NCLY_CHECK_PROOF_ROOT="${test_root}"
	trap 'rm -rf "${NCLY_CHECK_PROOF_ROOT}"' EXIT
	mkdir "${test_root}/bin" "${test_root}/api"
	cat >"${test_root}/bin/gh" <<'SCRIPT'
#!/usr/bin/env bash
case "$2" in
*/workflows/check.yml/runs\?*) exec cat "${NCLY_TEST_API}/runs" ;;
*/runs/*/jobs\?*) id="${2##*/runs/}"; exec cat "${NCLY_TEST_API}/${id%%/*}" ;;
esac
exit 1
SCRIPT
	chmod 755 "${test_root}/bin/gh"
	export PATH="${test_root}/bin:${PATH}" NCLY_TEST_API="${test_root}/api" GITHUB_REPOSITORY=owner/repo GITHUB_RUN_ID=99

	# A green run proves its tier, and full covers any.
	fct_runs "$(fct_run 10 completed success)"
	fct_job 10 success 'Proved full on main'
	fct_expect true 'run 10 proved' "${sha}" full
	fct_expect true 'run 10 proved' "${sha}" any 7 main
	fct_job 10 success 'Proved affected on main'
	fct_expect true 'run 10 proved' "${sha}" any 7 main

	# main never skips after a pull request that ran the affected tier only.
	fct_expect false 'no earlier run proved' "${sha}" full
	# A green run without the step names no tier, as the runs before this script.
	fct_job 10 success 'Run full checks'
	fct_expect false 'no earlier run proved' "${sha}" full
	# The step must have run and passed, and so must its job.
	fct_job 10 success 'Proved full on main' skipped
	fct_expect false 'no earlier run proved' "${sha}" full
	fct_job 10 failure 'Proved full on main'
	fct_expect false 'no earlier run proved' "${sha}" full

	# Another base, another pull request, or another commit proves nothing.
	fct_job 10 success 'Proved full on other'
	fct_expect false 'no earlier run proved' "${sha}" any 7 main
	fct_job 10 success 'Proved full on main'
	fct_expect false 'no earlier run proved' "${sha}" any 8 main
	fct_runs "$(fct_run 10 completed success 7 2222222222222222222222222222222222222222)"
	fct_expect false 'no earlier run proved' "${sha}" full

	# The newest verdict decides. A run that reused the proof keeps it, and a cancelled run has none.
	fct_runs "$(fct_run 10 completed success)" "$(fct_run 11 completed failure)"
	fct_expect false 'run 11 ended with failure' "${sha}" full
	fct_runs "$(fct_run 10 completed success)" "$(fct_run 11 in_progress null)"
	fct_expect false 'run 11 still runs' "${sha}" full
	fct_runs "$(fct_run 10 completed success)" "$(fct_run 11 completed success)" "$(fct_run 12 completed cancelled)"
	fct_job 11 success 'Look for an earlier proof'
	fct_expect true 'run 10 proved' "${sha}" full
	# A run never proves itself.
	fct_runs "$(fct_run 99 completed success)"
	fct_job 99 success 'Proved full on main'
	fct_expect false 'no earlier run proved' "${sha}" full

	# A broken lookup runs the checks.
	fct_runs "$(fct_run 10 completed success)"
	rm "${test_root}/api/10"
	fct_expect false 'the API gave no jobs of run 10' "${sha}" full
	printf 'not json\n' >"${test_root}/api/10"
	fct_expect false 'no readable jobs of run 10' "${sha}" full
	printf '{"message": "rate limit"}\n' >"${test_root}/api/runs"
	fct_expect false 'no readable list of runs' "${sha}" full
	rm "${test_root}/api/runs"
	fct_expect false 'the API gave no list of runs' "${sha}" full
	printf '#!/bin/sh\nexit 127\n' >"${test_root}/bin/jq"
	chmod 755 "${test_root}/bin/jq"
	printf '{}\n' >"${test_root}/api/runs"
	fct_expect false 'no readable list of runs' "${sha}" full
	rm "${test_root}/bin/jq"
	fct_expect false 'no full commit SHA' main full
	fct_expect false 'unknown tier' "${sha}" complete
	fct_expect false 'incomplete pull request' "${sha}" any 7
	GITHUB_RUN_ID='' fct_expect false 'no run identity' "${sha}" full

	# The workflow must write the name that the script reads.
	local workflow
	workflow="$(cd "${BASH_SOURCE[0]%/*}/.." && pwd -P)/.github/workflows/check.yml"
	# shellcheck disable=SC2016
	grep -qF -- "- name: Proved \${{ steps.scope.outputs.full == 'true' && 'full' || 'affected' }} on \${{ github.event.pull_request.base.ref || 'main' }}" "${workflow}"
	grep -qE '^  check:$' "${workflow}"
	printf 'check-proof.sh reuses a run only on a positive proof of the commit, in the needed tier\n'
}

fct_main
exit 0

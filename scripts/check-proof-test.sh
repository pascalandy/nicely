#!/usr/bin/env bash
# check-proof-test.sh proves that check-proof.sh reuses a run only for the events that may,
# and only on a positive proof of the same commit, tier, and base.
# It also pins the lines of the Check workflow that this proof needs.
set -Eeuo pipefail
trap 'printf "%s: line %s failed: %s\n" "${BASH_SOURCE[0]##*/}" "${LINENO}" "${BASH_COMMAND}" >&2' ERR

sha=1111111111111111111111111111111111111111
other=2222222222222222222222222222222222222222
readonly sha other

# fct_push writes the event of a push to the branch.
fct_push() {
	jq -n --arg ref "refs/heads/${1}" --arg sha "${sha}" '{ref: $ref, after: $sha}' >"${test_root}/event"
	export GITHUB_EVENT_NAME=push
}

# fct_pull <action> <base> <labels of the pull request> <extra event fields> writes its event.
fct_pull() {
	jq -n --arg action "${1}" --arg base "${2}" --argjson labels "${3}" --argjson extra "${4}" --arg sha "${sha}" \
		'{action: $action, pull_request: {head: {sha: $sha}, base: {ref: $base}, labels: ($labels | map({name: .}))}} + $extra' >"${test_root}/event"
	export GITHUB_EVENT_NAME=pull_request
}

# fct_run prints one run of the API: its ID, status, conclusion, start, commit, and the repository of its branch.
fct_run() {
	jq -nc --argjson id "${1}" --arg status "${2}" --arg conclusion "${3}" --arg start "2026-12-24T10:${4:-${1}}:00Z" --arg sha "${5:-${sha}}" --arg repo "${6:-owner/repo}" \
		'{id: $id, run_started_at: $start, created_at: $start, head_repository: {full_name: $repo}, head_sha: $sha, status: $status, conclusion: $conclusion}'
}

# fct_runs writes the list of runs that the fake gh answers, in the given order.
fct_runs() {
	printf '%s\n' "$@" | jq -s '{total_count: length, workflow_runs: .}' >"${test_root}/api/runs"
}

# fct_job <run> <conclusion of the job> <step> [<conclusion of the step>] [<name of the job>] writes a job.
fct_job() {
	jq -nc --arg job "${2}" --arg step "${3}" --arg conclusion "${4:-success}" --arg name "${5:-check}" \
		'{jobs: [{name: $name, conclusion: $job, steps: [{name: "Check out", conclusion: "success"}, {name: $step, conclusion: $conclusion}]}]}' \
		>"${test_root}/api/${1}"
}

fct_expect() {
	local want="${1}" reason="${2}" got
	got="$(bash "${script}" 2>/dev/null)"
	if [[ "${got}" != "reuse=${want}"$'\n'"reason="*"${reason}"* ]]; then
		printf 'check-proof.sh: got %q, want reuse=%s with "%s", at line %s\n' "${got}" "${want}" "${reason}" "${BASH_LINENO[0]}" >&2
		exit 1
	fi
}

fct_events() {
	fct_runs "$(fct_run 10 completed success)"
	fct_job 10 success 'Proved full on main'
	fct_push main
	fct_expect true 'run 10 proved'
	fct_push topic
	fct_expect false 'always runs'
	fct_pull edited main '[]' '{"changes": {"body": {"from": "old"}}}'
	fct_expect true 'run 10 proved'
	fct_pull labeled main '["docs"]' '{"label": {"name": "docs"}}'
	fct_expect true 'run 10 proved'
	fct_pull unlabeled main '[]' '{"label": {"name": "docs"}}'
	fct_expect true 'run 10 proved'

	# A new base, a change of epic-close, and each other action run the checks.
	fct_pull edited main '[]' '{"changes": {"base": {"ref": {"from": "topic"}}}}'
	fct_expect false 'always runs'
	fct_pull labeled main '["epic-close"]' '{"label": {"name": "epic-close"}}'
	fct_expect false 'always runs'
	fct_pull unlabeled main '[]' '{"label": {"name": "epic-close"}}'
	fct_expect false 'always runs'
	for action in opened synchronize reopened ready_for_review; do
		fct_pull "${action}" main '[]' '{}'
		fct_expect false 'always runs'
	done

	# main and epic closure refuse the affected tier. Any other pull request accepts it.
	fct_job 10 success 'Proved affected on main'
	fct_push main
	fct_expect false 'no earlier run proved'
	fct_pull edited main '["epic-close"]' '{"changes": {}}'
	fct_expect false 'no earlier run proved'
	fct_pull edited main '["docs"]' '{"changes": {}}'
	fct_expect true 'run 10 proved'
}

fct_proofs() {
	fct_push main
	fct_runs "$(fct_run 10 completed success)"
	# The conclusion of a run names no tier. The step must have run and passed, in the job check.
	fct_job 10 success 'Run full checks'
	fct_expect false 'no earlier run proved'
	fct_job 10 success 'Not Proved full on main'
	fct_expect false 'no earlier run proved'
	fct_job 10 success 'Proved full on main' skipped
	fct_expect false 'no earlier run proved'
	fct_job 10 failure 'Proved full on main'
	fct_expect false 'no earlier run proved'
	fct_job 10 success 'Proved full on main' success other
	fct_expect false 'no earlier run proved'
	# Another base or another commit proves nothing.
	fct_job 10 success 'Proved full on main-2'
	fct_expect false 'no earlier run proved'
	fct_job 10 success 'Proved full on main'
	fct_runs "$(fct_run 10 completed success 10 "${other}")"
	fct_expect false 'no earlier run proved'
	# A run of a fork proves nothing, and its red verdict blocks nothing.
	fct_runs "$(fct_run 10 completed success 10 "${sha}" fork/repo)"
	fct_expect false 'no earlier run proved'
	fct_runs "$(fct_run 11 completed failure 11 "${sha}" fork/repo)" "$(fct_run 10 completed success)"
	fct_expect true 'run 10 proved'
	# A run never proves itself.
	fct_runs "$(fct_run 99 completed success)"
	fct_job 99 success 'Proved full on main'
	fct_expect false 'no earlier run proved'

	# The latest verdict decides, in any order of the list.
	fct_runs "$(fct_run 11 completed failure)" "$(fct_run 10 completed success)"
	fct_expect false 'run 11 ended with failure'
	fct_runs "$(fct_run 10 completed success)" "$(fct_run 11 completed failure)"
	fct_expect false 'run 11 ended with failure'
	fct_runs "$(fct_run 11 completed success)" "$(fct_run 10 completed failure 12)"
	fct_job 11 success 'Proved full on main'
	fct_expect false 'run 10 ended with failure'
	# The API counts in seconds, and a run that failed to start has no start.
	fct_runs "$(fct_run 11 completed failure 10)" "$(fct_run 10 completed success)"
	fct_expect false 'run 11 ended with failure'
	fct_runs "$(fct_run 11 completed startup_failure | jq -c '.run_started_at = null')" "$(fct_run 10 completed success)"
	fct_expect false 'run 11 ended with startup_failure'
	# A run that reused the proof, a cancelled run, and a run that waits leave it in place.
	fct_runs "$(fct_run 13 in_progress null)" "$(fct_run 12 completed cancelled)" "$(fct_run 11 completed success)" "$(fct_run 10 completed success)"
	fct_job 11 success 'Look for an earlier proof'
	fct_expect true 'run 10 proved'
}

fct_broken_lookup() {
	fct_push main
	fct_runs "$(fct_run 10 completed success)"
	jq '.total_count = 101' "${test_root}/api/runs" >"${test_root}/api/more"
	mv "${test_root}/api/more" "${test_root}/api/runs"
	fct_expect false 'no readable list of runs'
	fct_runs "$(fct_run 10 completed success)"
	rm "${test_root}/api/10"
	fct_expect false 'the API gave no jobs of run 10'
	printf 'not json\n' >"${test_root}/api/10"
	fct_expect false 'no readable jobs of run 10'
	printf '{"message": "rate limit"}\n' >"${test_root}/api/runs"
	fct_expect false 'no readable list of runs'
	rm "${test_root}/api/runs"
	fct_expect false 'the API gave no list of runs'
	GITHUB_RUN_ID='' fct_expect false 'no run identity'
	printf '{"ref": "refs/heads/main", "after": "short"}\n' >"${test_root}/event"
	fct_expect false 'no commit or base'
	printf 'not json\n' >"${test_root}/event"
	fct_expect false 'no readable event'
	rm "${test_root}/event"
	fct_expect false 'no readable event'
}

# fct_step prints the step of the workflow with this name, up to the next step.
fct_step() {
	awk -v name="      - name: ${1}" 'index($0, "      - ") == 1 || index($0, "      #") == 1 { keep = 0 } $0 == name { keep = 1 } keep' "${workflow}"
}

# The expressions run on GitHub alone, so the test pins their text.
# shellcheck disable=SC2016
fct_workflow() {
	local workflow proved name
	workflow="$(cd "${BASH_SOURCE[0]%/*}/.." && pwd -P)/.github/workflows/check.yml"
	grep -qE '^  check:$' "${workflow}"
	[[ "$(grep -c 'cancel-in-progress' "${workflow}")" == 1 ]]
	grep -qxF -- "  cancel-in-progress: \${{ github.event_name == 'pull_request' && !(github.event.action == 'edited' && !github.event.changes.base || contains(fromJSON('[\"labeled\", \"unlabeled\"]'), github.event.action) && github.event.label.name != 'epic-close') }}" "${workflow}"
	proved="Proved \${{ steps.scope.outputs.full == 'true' && 'full' || 'affected' }} on \${{ github.event.pull_request.base.ref || github.ref_name }}"
	[[ "$(fct_step "${proved}" | sed -n 2p)" == "        if: steps.proof.outputs.reuse != 'true'" ]]
	# The proof comes last, so every check before it passed.
	[[ "$(grep -E '^      - name: ' "${workflow}" | tail -1)" == "      - name: ${proved}" ]]
	if grep -E 'always\(\)|continue-on-error|failure\(\)' "${workflow}" >&2; then return 1; fi
	for name in 'Run affected checks' 'Run full checks' 'Select scope'; do
		[[ -n "$(fct_step "${name}")" ]]
	done
}

fct_main() {
	local script test_root action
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
	export PATH="${test_root}/bin:${PATH}" NCLY_TEST_API="${test_root}/api"
	export GITHUB_REPOSITORY=owner/repo GITHUB_RUN_ID=99 GITHUB_EVENT_PATH="${test_root}/event"
	fct_events
	fct_proofs
	fct_broken_lookup
	fct_workflow
	printf 'check-proof.sh reuses a run only on a positive proof of the commit, its tier, and its base\n'
}

fct_main
exit 0

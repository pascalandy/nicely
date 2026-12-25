#!/usr/bin/env bash
# check-jobs-test.sh proves that the jobs of the Check workflow lose no check:
# the matrix holds each part of check.sh once, the parts hold each check once, and
# check-verdict.sh is green only when each job that the plan chose passed.
set -Eeuo pipefail
trap 'printf "%s: line %s failed: %s\n" "${BASH_SOURCE[0]##*/}" "${LINENO}" "${BASH_COMMAND}" >&2' ERR

# fct_verdict <wanted exit> <plan> <reuse> <full> <affected job> <full jobs>
fct_verdict() {
	local status=0
	PLAN="${2}" REUSE="${3}" FULL="${4}" AFFECTED_JOB="${5}" FULL_JOBS="${6}" bash "${root}/scripts/check-verdict.sh" >/dev/null 2>&1 || status=$?
	if [[ "${status}" != "${1}" ]]; then
		printf 'check-verdict.sh: exit %s, want %s, for %s\n' "${status}" "${1}" "${*:2}" >&2
		exit 1
	fi
}

# fct_verdicts tries every combination. Three of them are green, and every other one is red.
fct_verdicts() {
	local plan reuse full affected parts want green=0
	for plan in success failure cancelled skipped ''; do
		for reuse in true false ''; do
			for full in true false ''; do
				for affected in success failure cancelled skipped ''; do
					for parts in success failure cancelled skipped ''; do
						want=1
						case "${plan}/${reuse}/${full}/${affected}/${parts}" in
						success/true//skipped/skipped | success/false/true/skipped/success | success/false/false/success/skipped)
							want=0
							green=$((green + 1))
							;;
						esac
						fct_verdict "${want}" "${plan}" "${reuse}" "${full}" "${affected}" "${parts}"
					done
				done
			done
		done
	done
	[[ "${green}" == 3 ]]
}

# fct_parts compares the matrix with the parts, then runs each part with a stub just,
# which logs its checks instead of running them.
fct_parts() {
	local matrix part
	matrix="$(sed -n 's/^        part: \[\(.*\)\]$/\1/p' "${workflow}" | tr -d ' ' | tr ',' '\n')"
	diff -u <(bash "${root}/scripts/check.sh" --parts) <(printf '%s\n' "${matrix}")
	mkdir "${test_root}/bin"
	cat >"${test_root}/bin/just" <<'SCRIPT'
#!/usr/bin/env bash
shift 4
printf '%s\n' "$*" >>"${NCLY_CHECK_JOBS_LOG}"
SCRIPT
	# check.sh refuses an old python3 before any check, and macOS ships one.
	printf '#!/bin/sh\necho 3.12.7\n' >"${test_root}/bin/python3"
	chmod 755 "${test_root}/bin/just" "${test_root}/bin/python3"
	NCLY_CHECK_JOBS_LOG="${test_root}/whole" PATH="${test_root}/bin:${PATH}" bash "${root}/scripts/check.sh" 2>/dev/null
	for part in ${matrix}; do
		NCLY_CHECK_JOBS_LOG="${test_root}/split" PATH="${test_root}/bin:${PATH}" bash "${root}/scripts/check.sh" --part "${part}" 2>/dev/null
	done
	diff -u <(sort "${test_root}/whole") <(sort "${test_root}/split")
	for part in none list ''; do
		if PATH="${test_root}/bin:${PATH}" bash "${root}/scripts/check.sh" --part "${part}" >/dev/null 2>&1; then
			printf 'check.sh --part "%s" passed without a check\n' "${part}" >&2
			return 1
		fi
	done
	if bash "${root}/scripts/template-test.sh" named upgrade >/dev/null 2>&1; then return 1; fi
}

# fct_job prints the job of the workflow with this name.
fct_job() {
	awk -v name="  ${1}:" '/^  [a-z]+:$/ { keep = $0 == name } keep' "${workflow}"
}

# shellcheck disable=SC2016
fct_wiring() {
	# check runs always, waits for each other job, and hands each result to the script.
	diff -u <(sed -n 's/^  \([a-z]*\):$/\1/p' <(sed -n '/^jobs:$/,$p' "${workflow}")) <(printf 'plan\naffected\nfull\ncheck\n')
	grep -qx '    needs: \[plan, affected, full\]' <(fct_job check)
	grep -qx '    if: always()' <(fct_job check)
	[[ "$(grep -c 'always()' "${workflow}")" == 1 ]]
	grep -qxF '          PLAN: ${{ needs.plan.result }}' <(fct_job check)
	grep -qxF '          REUSE: ${{ needs.plan.outputs.reuse }}' <(fct_job check)
	grep -qxF '          FULL: ${{ needs.plan.outputs.full }}' <(fct_job check)
	grep -qxF '          AFFECTED_JOB: ${{ needs.affected.result }}' <(fct_job check)
	grep -qxF '          FULL_JOBS: ${{ needs.full.result }}' <(fct_job check)
	grep -qxF '        run: bash scripts/check-verdict.sh' <(fct_job check)
	grep -qxF "    if: needs.plan.outputs.reuse != 'true' && needs.plan.outputs.full == 'false'" <(fct_job affected)
	grep -qxF "    if: needs.plan.outputs.reuse != 'true' && needs.plan.outputs.full == 'true'" <(fct_job full)
	grep -qF -- '--part "${PART}"' <(fct_job full)
	# A step of the job check may never skip its verdict, and no failure may stay hidden.
	[[ "$(fct_job check | grep -c '^        if: ')" == 1 ]]
	if grep -E 'continue-on-error|failure\(\)' "${workflow}" "${root}/.github/actions/setup/action.yml" >&2; then return 1; fi
}

fct_main() {
	local root workflow test_root
	root="$(cd "${BASH_SOURCE[0]%/*}/.." && pwd -P)"
	workflow="${root}/.github/workflows/check.yml"
	test_root="$(mktemp -d "${TMPDIR:-/tmp}/ncly-check-jobs-test.XXXXXXXX")"
	readonly NCLY_CHECK_JOBS_ROOT="${test_root}"
	trap 'rm -rf "${NCLY_CHECK_JOBS_ROOT}"' EXIT
	fct_verdicts
	fct_parts
	fct_wiring
	printf 'the jobs of the Check workflow hold each check once, and check requires each of them\n'
}

fct_main
exit 0

#!/usr/bin/env bash
# check-verdict.sh gives the verdict of the job check in the Check workflow. It exits 0
# only when each job that the plan chose passed, and each other job was skipped.
#
# It reads the results of the jobs from the environment: PLAN, AFFECTED_JOB, and FULL_JOBS,
# and the choices of the plan: REUSE and FULL. GitHub counts a skipped job as green,
# so a job that is skipped without a reason of the plan fails here.
set -Eeuo pipefail

fct_require() {
	if [[ "${2}" != "${3}" ]]; then
		printf 'check: the job %s ended with "%s", and the plan needs "%s"\n' "${1}" "${2}" "${3}" >&2
		exit 1
	fi
}

fct_main() {
	fct_require plan "${PLAN:-}" success
	case "${REUSE:-}/${FULL:-}" in
	true/)
		fct_require affected "${AFFECTED_JOB:-}" skipped
		fct_require full "${FULL_JOBS:-}" skipped
		echo "check: an earlier run proved this commit"
		;;
	false/true)
		fct_require affected "${AFFECTED_JOB:-}" skipped
		fct_require full "${FULL_JOBS:-}" success
		echo "check: every part of the full tier passed"
		;;
	false/false)
		fct_require affected "${AFFECTED_JOB:-}" success
		fct_require full "${FULL_JOBS:-}" skipped
		echo "check: the affected tier passed"
		;;
	*)
		printf 'check: the plan is unclear: reuse="%s", full="%s"\n' "${REUSE:-}" "${FULL:-}" >&2
		exit 1
		;;
	esac
}

fct_main

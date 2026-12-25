#!/usr/bin/env bash
# check-proof.sh tells the Check workflow whether an earlier run already proved this commit.
#
#   check-proof.sh <sha> <needed tier: any|full> [<pull request> <base branch>]
#
# It prints reuse=<true|false> and reason=<text> for GITHUB_OUTPUT, and always exits 0.
# Only a positive proof gives true. An API error, a red run, a run in progress, or an
# unknown answer gives false, so the workflow runs its checks.
#
# The proof is a step of the job "check" that ran and passed, named
# "Proved <tier> on <base branch>". The conclusion of a run never names its tier.
# With a pull request, the proof must come from that pull request and that base.
set -Eeuo pipefail

fct_answer() {
	printf 'reuse=%s\nreason=%s\n' "${1}" "${2}"
	exit 0
}

fct_main() {
	local sha="${1:-}" tier="${2:-}" pull="${3:-}" base="${4:-}" api runs jobs verdict
	[[ "${sha}" =~ ^[0-9a-f]{40}$ ]] || fct_answer false "no full commit SHA"
	[[ "${tier}" == any || "${tier}" == full ]] || fct_answer false "unknown tier"
	[[ -z "${pull}" || ("${pull}" =~ ^[0-9]+$ && -n "${base}") ]] || fct_answer false "incomplete pull request"
	[[ "${GITHUB_RUN_ID:-}" =~ ^[0-9]+$ && -n "${GITHUB_REPOSITORY:-}" ]] || fct_answer false "no run identity"
	api="repos/${GITHUB_REPOSITORY}/actions"

	runs="$(gh api "${api}/workflows/check.yml/runs?head_sha=${sha}&per_page=100")" || fct_answer false "the API gave no list of runs"
	# One line per earlier run, newest first: its ID, status, and conclusion.
	# shellcheck disable=SC2016
	runs="$(jq -er --arg sha "${sha}" --arg self "${GITHUB_RUN_ID}" --arg pull "${pull}" '
		if .total_count > (.workflow_runs | length) then error("more runs than one page") else . end
		| [.workflow_runs[]
			| select(.head_sha == $sha and (.id | tostring) != $self)
			| select($pull == "" or any(.pull_requests[]?; (.number | tostring) == $pull))]
		| sort_by(.run_number) | reverse
		| map("\(.id) \(.status) \(.conclusion)") | join("\n")' <<<"${runs}")" || fct_answer false "no readable list of runs"

	while read -r id status conclusion; do
		[[ -n "${id}" ]] || continue
		[[ "${status}" == completed ]] || fct_answer false "run ${id} still runs"
		# A cancelled run gives no verdict. The base in the name of the proof keeps
		# an older proof of another base from replacing it.
		[[ "${conclusion}" != cancelled ]] || continue
		[[ "${conclusion}" == success ]] || fct_answer false "run ${id} ended with ${conclusion}"
		jobs="$(gh api "${api}/runs/${id}/jobs?per_page=100")" || fct_answer false "the API gave no jobs of run ${id}"
		# shellcheck disable=SC2016
		verdict="$(jq -er --arg tier "${tier}" --arg pull "${pull}" --arg base "${base}" '
			[.jobs[] | select(.name == "check" and .conclusion == "success") | .steps[]
				| select(.conclusion == "success") | .name | capture("^Proved (?<tier>affected|full) on (?<base>.+)$")
				| select(.tier == "full" or $tier == "any")
				| select($pull == "" or .base == $base)]
			| if length > 0 then "yes" else "no" end' <<<"${jobs}")" || fct_answer false "no readable jobs of run ${id}"
		[[ "${verdict}" != yes ]] || fct_answer true "run ${id} proved ${sha} in the needed tier"
	done <<<"${runs}"
	fct_answer false "no earlier run proved ${sha} in the needed tier"
}

fct_main "$@"

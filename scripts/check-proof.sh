#!/usr/bin/env bash
# check-proof.sh tells the Check workflow whether an earlier run already proved this commit.
#
# It reads the event of the workflow from GITHUB_EVENT_NAME and GITHUB_EVENT_PATH.
# It prints reuse=<true|false> and reason=<text> for GITHUB_OUTPUT, and always exits 0.
# Only a positive proof gives true. Every other answer runs the checks, also an API error.
#
# These events may reuse a proof. Any other event runs the checks:
#   - a push to main, which needs the full tier
#   - an edit of the text or of a label of a pull request, but of neither its base nor epic-close
#
# The proof is a step of the job "check" that ran and passed, named "Proved <tier> on <base>".
# The conclusion of a run never names its tier.
set -Eeuo pipefail

fct_answer() {
	printf 'reuse=%s\nreason=%s\n' "${1}" "${2}"
	exit 0
}

# fct_need prints the commit, the needed tier, and the base branch of the event, or nothing when the event reuses no proof.
fct_need() {
	jq -r --arg event "${GITHUB_EVENT_NAME:-}" '
		if $event == "push" and .ref == "refs/heads/main" then "\(.after) full main"
		elif $event == "pull_request" and (
			(.action == "edited" and .changes.base == null)
			or ((.action == "labeled" or .action == "unlabeled") and .label.name != "epic-close"))
		then .pull_request
			| (if any(.labels[]; .name == "epic-close") then "full" else "any" end) as $tier
			| "\(.head.sha) \($tier) \(.base.ref)"
		else empty end' "${GITHUB_EVENT_PATH:-}"
}

fct_main() {
	local need sha tier base api runs jobs proved id conclusion
	need="$(fct_need)" || fct_answer false "no readable event"
	[[ -n "${need}" ]] || fct_answer false "this event always runs the checks"
	read -r sha tier base <<<"${need}"
	[[ "${sha}" =~ ^[0-9a-f]{40}$ && -n "${base}" ]] || fct_answer false "no commit or base in the event"
	[[ "${GITHUB_RUN_ID:-}" =~ ^[0-9]+$ && -n "${GITHUB_REPOSITORY:-}" ]] || fct_answer false "no run identity"
	api="repos/${GITHUB_REPOSITORY}/actions"

	runs="$(gh api "${api}/workflows/check.yml/runs?head_sha=${sha}&per_page=100")" || fct_answer false "the API gave no list of runs"
	# One line per earlier run of this repository that ended, with its ID and conclusion. A fork
	# chooses its own caches, so its run proves nothing. The latest start comes first, because a
	# second attempt of an old run is newer than its number.
	# shellcheck disable=SC2016
	runs="$(jq -er --arg sha "${sha}" --arg self "${GITHUB_RUN_ID}" --arg repo "${GITHUB_REPOSITORY}" '
		if .total_count > (.workflow_runs | length) then error("more runs than one page") else . end
		| [.workflow_runs[] | select(.head_sha == $sha and .head_repository.full_name == $repo and (.id | tostring) != $self and .status == "completed")]
		| sort_by([.run_started_at // .created_at, .id]) | reverse
		| map("\(.id) \(.conclusion)") | join("\n")' <<<"${runs}")" || fct_answer false "no readable list of runs"

	while read -r id conclusion; do
		[[ -n "${id}" ]] || continue
		# A cancelled run gives no verdict, and the base in the name of a proof keeps an
		# older proof of another base from standing in for it.
		[[ "${conclusion}" != cancelled ]] || continue
		[[ "${conclusion}" == success ]] || fct_answer false "run ${id} ended with ${conclusion}"
		jobs="$(gh api "${api}/runs/${id}/jobs?per_page=100")" || fct_answer false "the API gave no jobs of run ${id}"
		# shellcheck disable=SC2016
		proved="$(jq -er --arg tier "${tier}" --arg base "${base}" '
			[.jobs[] | select(.name == "check" and .conclusion == "success")
				| .steps[] | select(.conclusion == "success") | .name
				| select(. == "Proved full on \($base)" or ($tier == "any" and . == "Proved affected on \($base)"))]
			| if length > 0 then "yes" else "no" end' <<<"${jobs}")" || fct_answer false "no readable jobs of run ${id}"
		[[ "${proved}" != yes ]] || fct_answer true "run ${id} proved ${sha} on ${base}, tier ${tier}"
	done <<<"${runs}"
	fct_answer false "no earlier run proved ${sha} on ${base}, tier ${tier}"
}

fct_main

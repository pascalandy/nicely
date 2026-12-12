#!/usr/bin/env bash
# Assert the isolated signoff receipt used by signoff-test.sh.
fct_receipt() {
	local root="$1" sha="$2" check="$3" signoff="$4" receipt
	receipt="$(sed -n 's/^signoff: receipt in //p' "${root}/output")"
	[[ "${receipt}" == "${root}/cache/nicely/signoff/"*/receipt.json ]] || fct_fail 'receipt is not outside the repository'
	jq -e --arg sha "${sha}" --argjson check "${check}" --argjson signoff "${signoff}" '
        .sha == $sha and (.os == "linux" or .os == "darwin") and
        ([.tools.git, .tools.go, .tools.just, .tools.gh] | all(type == "string" and length > 0)) and
        (.checks | length == 1) and .checks[0].command[0] == "just" and .checks[0].exit == $check and
        (if $signoff == null then .signoff == null
         else .signoff.command == ["gh", "signoff", "--commit", $sha] and .signoff.exit == $signoff end)
    ' "${receipt}" >/dev/null || fct_fail 'receipt does not describe the actual run'
	[[ -s "${receipt%/*}/check.log" ]] || fct_fail 'receipt has no check log'
}

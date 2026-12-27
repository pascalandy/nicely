#!/usr/bin/env bash
# Run the exhaustive tier for just check-full. Preserve order and failure exits.
# --keep-going runs every check and reports each exit. Full checks include docs.
# --part runs the checks of one part, as each job of CI does. --parts lists the parts.
set -Eeuo pipefail

keep_going=""
check_flags="$*"
base=origin/main
part=""
list=""

# fct_part prints the part of a check. A check without a line here belongs to code, so no check is lost.
fct_part() {
	case "${1}" in
	test-go) echo go ;;
	race) echo race ;;
	test-kit) echo kit ;;
	test-tools) echo tools ;;
	test-shell) echo shell ;;
	template\ *) echo "${1/ /-}" ;;
	*) echo code ;;
	esac
}

while (($# > 0)); do
	case "$1" in
	--keep-going)
		keep_going=1
		shift
		;;
	--base)
		if (($# < 2)); then
			echo "usage: just check-full [--keep-going] [--base <ref>]" >&2
			exit 2
		fi
		base="$2"
		shift 2
		;;
	--part)
		if (($# < 2)); then
			echo "usage: just check-full --part <name>" >&2
			exit 2
		fi
		part="$2"
		if [[ -z "${part}" ]]; then
			echo "just check-full: --part needs a name" >&2
			exit 2
		fi
		shift 2
		;;
	--parts)
		list=1
		shift
		;;
	*)
		echo "usage: just check-full [--keep-going] [--base <ref>] [--part <name>]" >&2
		exit 2
		;;
	esac
done
checks=(fmt-check lint vet-other tidy-check test-go race test-kit test-tools test-shell "template named" "template whole" "template upgrade" python release-lint gitleaks-rules gitleaks "limits --base ${base}")
if [[ -n "${list}" ]]; then
	for check in "${checks[@]}"; do fct_part "${check}"; done | sort -u
	exit 0
fi
if [[ -n "${part}" ]]; then
	selected=()
	for check in "${checks[@]}"; do
		if [[ "$(fct_part "${check}")" == "${part}" ]]; then selected+=("${check}"); fi
	done
	if [[ "${#selected[@]}" == 0 ]]; then
		echo "just check-full: no check belongs to the part \"${part}\"" >&2
		exit 2
	fi
	checks=("${selected[@]}")
fi

root="$(cd "${BASH_SOURCE[0]%/*}/.." && pwd -P)"

# Without the minimum Python of transcript.py, each transcript scenario of test fails on its own,
# and the checks after test never run. preflight.sh checks it the same way.
minimum="$(sed -n 's/^# requires-python = ">=\([0-9.]*\)"$/\1/p' "$root/providers/transcript/python/transcript.py")"
if ! version="$(python3 -c 'import sys; print("%d.%d.%d" % sys.version_info[:3]); sys.exit(sys.version_info < tuple(map(int, sys.argv[1].split("."))))' "$minimum" 2>/dev/null)"; then
	found="is missing"
	if command -v python3 >/dev/null; then found="$version at $(command -v python3)"; fi
	printf 'just check-full: python3 %s: Python %s or later required\nhint: run under uv: uv run --no-project --python %s just check-full%s\n' "$found" "$minimum" "$minimum" "${check_flags:+ $check_flags}" >&2
	exit 1
fi

# A Ctrl-C stops every check, not only the one that runs.
trap 'exit 130' INT
trap 'exit 143' TERM

failed=0
summary=""
for check in "${checks[@]}"; do
	read -r -a words <<<"$check"
	label="${check%% --*}"
	code=0
	started="${SECONDS}"
	case "${words[0]}" in
	test-go | race | test-kit | test-tools) export NCLY_AUDIT_READERS=1 ;;
	*) unset NCLY_AUDIT_READERS ;;
	esac
	just --justfile "$root/justfile" --working-directory "$root" "${words[@]}" || code=$?
	printf 'check phase=%s seconds=%s exit=%s\n' "${label// /-}" "$((SECONDS - started))" "${code}" >&2
	if [[ -z "$keep_going" && "$code" != 0 ]]; then
		exit "$code"
	fi
	[[ "$code" == 0 ]] || failed=$((failed + 1))
	summary+="$(printf '%-16s exit %s' "${label}" "$code")"$'\n'
done
if [[ -n "$keep_going" ]]; then
	printf '\njust check-full --keep-going:\n%s' "$summary"
	if ((failed > 0)); then
		printf '%s of %s checks failed\n' "$failed" "${#checks[@]}"
		exit 1
	fi
	printf 'every check passed\n'
fi

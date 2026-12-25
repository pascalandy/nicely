#!/usr/bin/env bash
# Run the exhaustive tier for just check-full. Preserve order and failure exits.
# --keep-going runs every check and reports each exit. Full checks include docs.
set -Eeuo pipefail

keep_going=""
check_flags="$*"
base=origin/main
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
	*)
		echo "usage: just check-full [--keep-going] [--base <ref>]" >&2
		exit 2
		;;
	esac
done
checks=(fmt-check lint tidy-check test-go race test-kit test-tools test-shell template python release-lint gitleaks-rules gitleaks "limits --base ${base}")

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
	code=0
	started="${SECONDS}"
	just --justfile "$root/justfile" --working-directory "$root" "${words[@]}" || code=$?
	printf 'check phase=%s seconds=%s exit=%s\n' "${words[0]}" "$((SECONDS - started))" "${code}" >&2
	if [[ -z "$keep_going" && "$code" != 0 ]]; then
		exit "$code"
	fi
	[[ "$code" == 0 ]] || failed=$((failed + 1))
	summary+="$(printf '%-16s exit %s' "${words[0]}" "$code")"$'\n'
done
if [[ -n "$keep_going" ]]; then
	printf '\njust check-full --keep-going:\n%s' "$summary"
	if ((failed > 0)); then
		printf '%s of %s checks failed\n' "$failed" "${#checks[@]}"
		exit 1
	fi
	printf 'every check passed\n'
fi

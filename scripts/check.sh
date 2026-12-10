#!/usr/bin/env bash
# check.sh runs every check that signoff requires, in the order of checks, for
# just check. It stops at the first check that fails, with its exit code. With
# --keep-going, it runs every check, then prints each one with its exit code,
# and exits 1 when one failed. It first exits 1 when python3 is older than
# the transcript scenarios need. A clean commit that changes only docs runs
# docs_checks instead. It runs on macOS and Linux, with bash 3.2.
# scripts/check-test.sh proves it. See #357 and #380.
set -Eeuo pipefail

checks=(fmt-check lint tidy-check test race template python release-lint gitleaks-rules gitleaks "limits --base origin/main")
# A clean commit that changes only docs Markdown or plan Markdown/JSON runs only the checks that read them.
# Go code outside tools/ reads the docs of code_docs, so a change to one runs every check.
# Name a new such doc there. See #578.
docs_checks=(test-docs gitleaks "limits --base origin/main")
code_docs='^docs/north-star/(contract/|architecture\.md$|core-spec\.md$)'

keep_going=""
case "$*" in
"") ;;
--keep-going) keep_going=1 ;;
*)
	echo "usage: just check [--keep-going]" >&2
	exit 2
	;;
esac

root="$(cd "${BASH_SOURCE[0]%/*}/.." && pwd -P)"

# Without the minimum Python of transcript.py, each transcript scenario of test fails on its own,
# and the checks after test never run. preflight.sh checks it the same way.
minimum="$(sed -n 's/^# requires-python = ">=\([0-9.]*\)"$/\1/p' "$root/providers/transcript/python/transcript.py")"
if ! version="$(python3 -c 'import sys; print("%d.%d.%d" % sys.version_info[:3]); sys.exit(sys.version_info < tuple(map(int, sys.argv[1].split("."))))' "$minimum" 2>/dev/null)"; then
	found="is missing"
	if command -v python3 >/dev/null; then found="$version at $(command -v python3)"; fi
	printf 'just check: python3 %s: Python %s or later required\nhint: run under uv: uv run --no-project --python %s just check%s\n' "$found" "$minimum" "$minimum" "${*:+ $*}" >&2
	exit 1
fi

if [[ -z "$(git -C "$root" status --porcelain 2>/dev/null || echo dirty)" ]] &&
	changed="$(git -C "$root" diff --name-only origin/main...HEAD 2>/dev/null)" && [[ -n "$changed" ]] &&
	! grep -q -v -E '^docs/.*\.md$|^plan/.*\.(md|json)$' <<<"$changed" && ! grep -q -E "$code_docs" <<<"$changed"; then
	checks=("${docs_checks[@]}")
	printf 'just check: only docs changed since origin/main, so it runs: %s\n' "${checks[*]}"
fi

# A Ctrl-C stops every check, not only the one that runs.
trap 'exit 130' INT
trap 'exit 143' TERM

failed=0
summary=""
for check in "${checks[@]}"; do
	read -r -a words <<<"$check"
	code=0
	just --justfile "$root/justfile" --working-directory "$root" "${words[@]}" || code=$?
	if [[ -z "$keep_going" && "$code" != 0 ]]; then
		exit "$code"
	fi
	[[ "$code" == 0 ]] || failed=$((failed + 1))
	summary+="$(printf '%-16s exit %s' "${words[0]}" "$code")"$'\n'
done
if [[ -n "$keep_going" ]]; then
	printf '\njust check --keep-going:\n%s' "$summary"
	if ((failed > 0)); then
		printf '%s of %s checks failed\n' "$failed" "${#checks[@]}"
		exit 1
	fi
	printf 'every check passed\n'
fi

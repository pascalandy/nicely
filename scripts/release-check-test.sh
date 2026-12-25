#!/usr/bin/env bash
set -Eeuo pipefail
trap 'printf "%s: line %s failed: %s\n" "${BASH_SOURCE[0]##*/}" "${LINENO}" "${BASH_COMMAND}" >&2' ERR

fct_fails_with() {
	local expected="${1}" status=0
	shift
	"$@" >"${test_root}/stdout" 2>"${test_root}/stderr" || status=$?
	if [[ "${status}" != "${expected}" ]]; then
		cat "${test_root}/stderr" >&2
		printf 'Expected exit %s, got %s\n' "${expected}" "${status}" >&2
		exit 1
	fi
}

fct_main() {
	local script test_root scratch
	script="$(cd "${BASH_SOURCE[0]%/*}" && pwd -P)/release-check.sh"
	test_root="$(mktemp -d "${TMPDIR:-/tmp}/ncly-release-test.XXXXXXXX")"
	readonly NCLY_RELEASE_TEST_ROOT="${test_root}"
	trap 'rm -rf "${NCLY_RELEASE_TEST_ROOT}"' EXIT
	# macOS reaches TMPDIR through the /var link, and git prints the resolved path.
	# Reach the root through a link on every machine, so Linux proves the resolution too.
	mkdir "${test_root}/real"
	ln -s real "${test_root}/link"
	test_root="${test_root}/link"
	test_root="$(cd "${test_root}" && pwd -P)"
	mkdir -p "${test_root}/repo" "${test_root}/bin"
	cat >"${test_root}/bin/just" <<'SCRIPT'
#!/usr/bin/env bash
printf 'just %s\n' "$*" >>"${NCLY_TEST_CALLS}"
exit 1
SCRIPT
	cp "${test_root}/bin/just" "${test_root}/bin/go"
	chmod 755 "${test_root}/bin/just" "${test_root}/bin/go"
	export PATH="${test_root}/bin:${PATH}" NCLY_TEST_CALLS="${test_root}/calls" TMPDIR="${test_root}"
	cd "${test_root}/repo"
	git -c init.templateDir= init --quiet
	printf 'original\n' >source.txt
	git add source.txt
	git -c core.hooksPath=/dev/null -c commit.gpgsign=false -c user.name=Test -c user.email=test@example.com commit --quiet -m fixture
	fct_fails_with 2 bash "${script}" v01.2.3
	[[ ! -e "${test_root}/calls" ]]
	printf 'new\n' >untracked.txt
	fct_fails_with 1 bash "${script}" v0.0.1
	[[ ! -e "${test_root}/calls" ]]
	rm untracked.txt
	printf 'working change\n' >source.txt
	fct_fails_with 1 bash "${script}" v0.0.1
	[[ $(cat "${test_root}/calls") == "just translations" ]]
	scratch="$(sed -n 's/^Release rehearsal files retained at //p' "${test_root}/stderr")"
	cmp source.txt "${scratch}/tree/source.txt"
	[[ $(git show HEAD:source.txt) == original && -z $(git tag --list) ]]
	rm -rf "${scratch}"
	: >"${test_root}/calls"
	cat >"${test_root}/bin/just" <<'SCRIPT'
#!/usr/bin/env bash
printf 'just %s\n' "$*" >>"${NCLY_TEST_CALLS}"
[[ "$1" == translations ]]
SCRIPT
	fct_fails_with 1 bash "${script}" v0.0.1
	[[ $(cat "${test_root}/calls") == $'just translations\njust check-full' ]]
	rm -rf "$(sed -n 's/^Release rehearsal files retained at //p' "${test_root}/stderr")"
	: >"${test_root}/calls"
	cat >"${test_root}/bin/just" <<'SCRIPT'
#!/usr/bin/env bash
printf 'just %s\n' "$*" >>"${NCLY_TEST_CALLS}"
exit 0
SCRIPT
	chmod 755 "${test_root}/bin/just"
	cat >"${test_root}/bin/go" <<'SCRIPT'
#!/usr/bin/env bash
set -Eeuo pipefail
if [[ "${1:-}" == env ]]; then
	printf '%s\n' "${TMPDIR}"
	exit 0
fi
if [[ "${1:-}" == -C && "${3:-}" == env ]]; then
	printf 'go1.27.1\n'
	exit 0
fi
toplevel="$(git -c log.showSignature=false -c column.ui=never rev-parse --show-toplevel)"
printf '%s\n' "${toplevel}"
query_status=0
git -c log.showSignature=false -c column.ui=never config gpg.program || query_status=$?
[[ "${query_status}" == 1 && ! -s "${NCLY_BLOCKED_LOG}" ]]
push_status=0
git -c log.showSignature=false -c column.ui=never push origin HEAD:main || push_status=$?
blocked="$(grep -c 'git command blocked: push' "${NCLY_BLOCKED_LOG}" || true)"
if [[ "${push_status}" == 0 || "${blocked}" != 1 ]]; then
	printf 'Publisher passed the guard\n' >&2
	exit 1
fi
if git -c core.sshCommand=ssh status; then
	printf 'Unapproved git configuration passed the guard\n' >&2
	exit 1
fi
if git -c log.showSignature=false -c column.ui=never config gpg.program gpg; then
	printf 'Git configuration write passed the guard\n' >&2
	exit 1
fi
exit 77
SCRIPT
	fct_fails_with 77 bash "${script}" v0.0.1
	[[ $(cat "${test_root}/calls") == $'just translations\njust check-full' ]]
	scratch="$(sed -n 's/^Release rehearsal files retained at //p' "${test_root}/stderr")"
	[[ "$(cat "${test_root}/stdout")" == "${scratch}/tree" ]]
	[[ $(git show HEAD:source.txt) == original && -z $(git tag --list) ]]
	printf 'Release-check validation and working-source capture passed\n'
}

fct_main
exit 0

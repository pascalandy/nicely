#!/usr/bin/env bash
# test-parts-test.sh proves that the parts of test.sh run each Go package exactly once,
# so no change of the parts loses a test or repeats one. It runs no test.
set -Eeuo pipefail
trap 'printf "%s: line %s failed: %s\n" "${BASH_SOURCE[0]##*/}" "${LINENO}" "${BASH_COMMAND}" >&2' ERR

fct_main() {
	local root test_root part
	root="$(cd "${BASH_SOURCE[0]%/*}/.." && pwd -P)"
	test_root="$(mktemp -d "${TMPDIR:-/tmp}/ncly-test-parts-test.XXXXXXXX")"
	readonly NCLY_TEST_PARTS_ROOT="${test_root}"
	trap 'rm -rf "${NCLY_TEST_PARTS_ROOT}"' EXIT
	mkdir "${test_root}/bin"
	NCLY_REAL_GO="$(command -v go)"
	export NCLY_REAL_GO NCLY_TEST_PARTS_ROOT
	# The stub go lists packages for real. In place of go test, it logs the module folder and each package.
	cat >"${test_root}/bin/go" <<'SCRIPT'
#!/usr/bin/env bash
set -Eeuo pipefail
[[ " $* " != *" list "* ]] || exec "${NCLY_REAL_GO}" "$@"
if [[ "$1" == -C ]]; then cd "$2"; shift 2; fi
[[ "$1" == test ]] || exit 9
shift
race=plain
patterns=()
for arg in "$@"; do
	case "${arg}" in
	-race) race=race ;;
	-*) ;;
	*) patterns+=("${arg}") ;;
	esac
done
found="$("${NCLY_REAL_GO}" list "${patterns[@]}")"
sed "s|^|${race} |" <<<"${found}" >>"${NCLY_TEST_PARTS_ROOT}/ran"
SCRIPT
	chmod 755 "${test_root}/bin/go"
	for part in go race tools; do PATH="${test_root}/bin:${PATH}" bash "${root}/scripts/test.sh" "${part}"; done
	(
		cd "${root}"
		go list ./... ./testdata/providers/...
		go -C testdata/providers/standalone list ./...
		go -C testdata/providers/standalone-named list ./...
		go -C tools list ./cmd/...
	) | sort >"${test_root}/want"
	sed 's/^[a-z]* //' "${test_root}/ran" | sort >"${test_root}/got"
	diff -u "${test_root}/want" "${test_root}/got"
	# These packages start goroutines in their code. The race detector is their only run.
	for part in sdk/runner internal/cli providers/mpv/client providers/transcript tools/cmd/check; do
		grep -qx "race github.com/pascalandy/nicely/${part}" "${test_root}/ran"
	done
	printf 'the parts of just test run each of %s Go packages once\n' "$(wc -l <"${test_root}/got" | tr -d ' ')"
}

fct_main
exit 0

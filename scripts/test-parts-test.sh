#!/usr/bin/env bash
# test-parts-test.sh proves that the parts of test.sh run each Go package exactly once,
# so no change of the parts loses a test or repeats one. It runs no test.
set -Eeuo pipefail
trap 'printf "%s: line %s failed: %s\n" "${BASH_SOURCE[0]##*/}" "${LINENO}" "${BASH_COMMAND}" >&2' ERR

fct_main() {
	local root test_root part line recipe check
	local -a parts=() checks=()
	root="$(cd "${BASH_SOURCE[0]%/*}/.." && pwd -P)"
	test_root="$(mktemp -d "${TMPDIR:-/tmp}/ncly-test-parts-test.XXXXXXXX")"
	readonly NCLY_TEST_PARTS_ROOT="${test_root}"
	trap 'rm -rf "${NCLY_TEST_PARTS_ROOT}"' EXIT
	mkdir "${test_root}/bin"
	NCLY_REAL_GO="$(command -v go)"
	export NCLY_REAL_GO NCLY_TEST_PARTS_ROOT
	# The stub go lists packages for real. In place of go test, it logs race or plain, and each package.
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
	# The parts and the checks come from the scripts themselves, so a part that either one drops fails here.
	line="$(grep '^parts=(' "${root}/scripts/test.sh")"
	eval "${line}"
	# shellcheck disable=SC2034 # the checks assignment expands base
	local base=""
	line="$(grep '^checks=(' "${root}/scripts/check.sh")"
	eval "${line}"
	for part in "${parts[@]}"; do
		recipe=""
		for check in "${checks[@]}"; do
			case "${check%% *}" in "${part}" | "test-${part}") recipe="${check%% *}" ;; esac
		done
		if [[ -z "${recipe}" ]]; then
			printf 'just check-full runs no check for the part %s of just test\n' "${part}" >&2
			exit 1
		fi
		[[ "${part}" == shell ]] || PATH="${test_root}/bin:${PATH}" just --justfile "${root}/justfile" --working-directory "${root}" "${recipe}" 2>/dev/null
	done
	[[ " ${parts[*]} " == *" shell "* ]]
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
	for part in sdk/runner sdk/providertest internal/cli providers/mpv/client providers/transcript tools/cmd/check; do
		grep -qx "race github.com/pascalandy/nicely/${part}" "${test_root}/ran"
	done
	# The affected tier of just check reads the raced packages from this list.
	diff -u <(sed -n 's/^race //p' "${test_root}/ran" | sort) <(bash "${root}/scripts/test.sh" packages race | sort)
	# No other package runs beside the kit.
	: >"${test_root}/ran"
	PATH="${test_root}/bin:${PATH}" bash "${root}/scripts/test.sh" kit
	diff -u <(echo "race github.com/pascalandy/nicely/sdk/providertest") "${test_root}/ran"
	printf 'the parts of just test run each of %s Go packages once\n' "$(wc -l <"${test_root}/got" | tr -d ' ')"
}

fct_main
exit 0

#!/usr/bin/env bash
# go test -exec runs this wrapper in each package directory.
set -Eeuo pipefail
root="$(cd "${BASH_SOURCE[0]%/*}/.." && pwd -P)"
dir="$(pwd -P)"
[[ "${dir}" == "${root}"/* ]]
log="${NCLY_TEST_LOGS:?}/${dir#"${root}"/}/test.log"
mkdir -p "${log%/*}"
"$@" "-test.testlogfile=${log}"
[[ -s "${log}" ]]

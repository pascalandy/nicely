#!/usr/bin/env bash
# fleet-apply.sh installs this checkout with scripts/install.sh when its HEAD moved since the last
# install on this machine, and does nothing otherwise. fleet-pull of the fleet skill runs it through
# just fleet-apply after each fast-forward of the clone, so just merge installs main on every
# machine. It writes the installed commit to Nicely's state folder only after a successful install,
# so a failed install runs again at the next pull. scripts/fleet-apply-test.sh proves it.
set -Eeuo pipefail
cd "${BASH_SOURCE[0]%/*}/.."
[[ "${HOME:-}" == /* ]] || {
	echo "fleet-apply: HOME must be an absolute path" >&2
	exit 1
}
state="${XDG_STATE_HOME:-}"
[[ "$state" == /* ]] || state="$HOME/.local/state"
marker="$state/nicely/installed-commit"
head="$(git rev-parse HEAD)"
if [[ -f "$marker" && "$(<"$marker")" == "$head" ]]; then
	echo "already installed ${head:0:8}"
	exit 0
fi
bash scripts/install.sh
mkdir -p "${marker%/*}"
printf '%s\n' "$head" >"$marker"
echo "installed ${head:0:8}"

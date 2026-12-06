#!/usr/bin/env bash
# fleet-apply.sh installs this checkout with scripts/install.sh when its HEAD moved since the last
# install on this machine, and does nothing otherwise. fleet-pull of the fleet skill runs it through
# just fleet-apply after each fast-forward of the clone, so just merge installs main on every
# machine. It writes the installed commit to Nicely's state folder only after a successful install,
# so a failed install runs again at the next pull. A machine whose ncly comes from Homebrew alone
# keeps it, as a user's machine would, so a build never shadows it. scripts/fleet-apply-test.sh
# proves it.
set -Eeuo pipefail
cd "${BASH_SOURCE[0]%/*}/.."
[[ "${HOME:-}" == /* ]] || {
	echo "fleet-apply: HOME must be an absolute path" >&2
	exit 1
}
bin="${XDG_BIN_HOME:-}"
[[ "$bin" == /* ]] || bin="$HOME/.local/bin"
if [[ ! -e "$bin/ncly" ]] && command -v brew >/dev/null && [[ -e "$(brew --prefix)/bin/ncly" ]]; then
	echo "skipped: Homebrew installs ncly here"
	exit 0
fi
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

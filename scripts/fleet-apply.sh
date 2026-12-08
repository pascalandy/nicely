#!/usr/bin/env bash
# fleet-apply.sh installs this checkout with scripts/install.sh when its HEAD moved since the last
# install on this machine, and does nothing otherwise. fleet-pull of the fleet skill runs it through
# just fleet-apply after each pull of the clone, and each hour, so just merge installs main on every
# machine. It writes the installed commit to Nicely's state folder only after a successful install,
# so a failed install runs again at the next pull. A machine whose ncly comes from Homebrew alone
# keeps it, as a user's machine would, so a build never shadows it. There, it runs brew upgrade
# when the highest release tag of this checkout is higher than that ncly, and calls Homebrew at no
# other time. scripts/fleet-apply-test.sh proves it.
set -Eeuo pipefail
cd "${BASH_SOURCE[0]%/*}/.."
[[ "${HOME:-}" == /* ]] || {
	echo "fleet-apply: HOME must be an absolute path" >&2
	exit 1
}
# highest prints the highest of the releases on stdin, each as vX.Y.Z, and nothing when it gets none.
highest() {
	grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -t. -k1.2,1n -k2,2n -k3,3n | tail -n 1 || true
}
bin="${XDG_BIN_HOME:-}"
[[ "$bin" == /* ]] || bin="$HOME/.local/bin"
if [[ ! -e "$bin/ncly" ]] && command -v brew >/dev/null && [[ -e "$(brew --prefix)/bin/ncly" ]]; then
	brewed="$(brew --prefix)/bin/ncly"
	want="$(git tag --list 'v*' | highest)"
	have="$("$brewed" --version)"
	have="${have#ncly }"
	if [[ -z "$want" || "$(printf '%s\n%s\n' "$have" "$want" | highest)" == "$have" ]]; then
		echo "skipped: Homebrew installs ncly here"
		exit 0
	fi
	# The tap gets a release some minutes after its tag, so a tap that lags is not a failure.
	HOMEBREW_NO_ENV_HINTS=1 brew update --quiet
	HOMEBREW_NO_ENV_HINTS=1 brew upgrade pascalandy/tap/ncly
	have="$("$brewed" --version)"
	have="${have#ncly }"
	if [[ "$have" == "$want" ]]; then
		echo "upgraded: Homebrew installs ncly $want here"
	else
		echo "waiting: the Homebrew tap does not offer ncly $want yet"
	fi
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

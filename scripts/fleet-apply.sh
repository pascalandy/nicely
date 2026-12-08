#!/usr/bin/env bash
# fleet-apply.sh installs this checkout with scripts/install.sh when its HEAD moved since the last
# install on this machine, and does nothing otherwise. fleet-pull of the fleet skill runs it through
# just fleet-apply after each pull of the clone, and each hour, so just merge installs main on every
# machine. It writes the installed commit to Nicely's state folder only after a successful install,
# so a failed install runs again at the next pull. A machine whose ncly comes from Homebrew alone
# keeps it, as a user's machine would, so a build never shadows it. There, a release tag of this
# checkout that is higher than that ncly makes it read the formula of the tap, and it runs
# brew upgrade only when the formula offers a higher release. scripts/fleet-apply-test.sh proves it.
set -Eeuo pipefail
cd "${BASH_SOURCE[0]%/*}/.."
[[ "${HOME:-}" == /* ]] || {
	echo "fleet-apply: HOME must be an absolute path" >&2
	exit 1
}
formula="https://raw.githubusercontent.com/pascalandy/homebrew-tap/main/Formula/ncly.rb"

# highest prints the highest of the releases on stdin, each as vX.Y.Z, and nothing when it gets none.
highest() {
	grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -t. -k1.2,1n -k2,2n -k3,3n | tail -n 1 || true
}

# higher succeeds when release $1 is higher than release $2.
higher() {
	[[ "$1" != "$2" && "$(printf '%s\n%s\n' "$1" "$2" | highest)" == "$1" ]]
}

# brewed prints the release of the ncly at $1, and nothing when its version is no release.
brewed() {
	local version
	version="$("$1" --version)"
	printf '%s\n' "${version#ncly }" | highest
}

# follow upgrades the ncly that Homebrew links at $1, when the tap offers a higher release.
follow() {
	local want have offered now
	want="$(git tag --list 'v*' | highest)"
	if [[ -n "$want" ]]; then have="$(brewed "$1")"; fi
	if [[ -z "$want" || -z "$have" ]] || ! higher "$want" "$have"; then
		echo "skipped: Homebrew installs ncly here"
		return
	fi
	# A tag can have no release, and the tap gets a release some minutes after its tag. So the
	# formula decides, and a tap that lags or does not answer is not a failure: the next run asks again.
	offered="$(curl --fail --silent --location --max-time 20 "$formula" 2>/dev/null | sed -n 's|.*/releases/download/\(v[0-9][0-9.]*\)/.*|\1|p' | highest || true)"
	if [[ -z "$offered" ]]; then
		echo "waiting: the Homebrew tap gives no release of ncly, such as without a network"
		return
	fi
	if ! higher "$offered" "$have"; then
		echo "waiting: the Homebrew tap does not offer ncly $want yet"
		return
	fi
	HOMEBREW_NO_ENV_HINTS=1 brew upgrade pascalandy/tap/ncly
	now="$(brewed "$1")"
	if [[ -n "$now" ]] && higher "$now" "$have"; then
		echo "upgraded: Homebrew installs ncly $now here"
	else
		echo "waiting: Homebrew did not install ncly $offered yet"
	fi
}

bin="${XDG_BIN_HOME:-}"
[[ "$bin" == /* ]] || bin="$HOME/.local/bin"
if [[ ! -e "$bin/ncly" ]] && command -v brew >/dev/null; then
	prefix="$(brew --prefix)"
	if [[ -e "$prefix/bin/ncly" ]]; then
		follow "$prefix/bin/ncly"
		exit 0
	fi
	# A failed upgrade can leave ncly in the Cellar without its link. A build would then shadow it.
	if [[ -d "$(brew --cellar)/ncly" ]]; then
		echo "fleet-apply: Homebrew holds ncly without its link in $prefix/bin: run brew link ncly" >&2
		exit 1
	fi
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

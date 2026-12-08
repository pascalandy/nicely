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

# highest prints the highest of the releases on stdin, and nothing when it gets none. A release is
# vX.Y.Z as release.yml accepts it, so no number has a leading zero.
highest() {
	grep -E '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' | sort -t. -k1.2,1n -k2,2n -k3,3n | tail -n 1 || true
}

# higher succeeds when release $1 is higher than release $2.
higher() {
	[[ "$1" != "$2" && "$(printf '%s\n%s\n' "$1" "$2" | highest)" == "$1" ]]
}

# brewed prints the release of the ncly at $1, and nothing when its version is no release. It
# fails when that ncly does not run.
brewed() {
	local version
	version="$("$1" --version)" || {
		echo "fleet-apply: $1 --version failed" >&2
		return 1
	}
	printf '%s\n' "${version#ncly }" | highest
}

# offered prints the release that the formula of the tap installs, and nothing when the download
# fails or holds no such line. Only a whole download counts, and only the url line of the formula.
offered() {
	local body
	body="$(curl --fail --silent --location --max-time 20 "$formula" 2>/dev/null)" || return 0
	printf '%s\n' "$body" | sed -nE 's|^  url "https://github\.com/pascalandy/nicely/releases/download/([^/"]+)/.*|\1|p' | highest
}

# follow upgrades the ncly that Homebrew links at $1, when the tap offers a higher release.
follow() {
	local want have offered now
	want="$(git tag --list 'v*' | highest)"
	if [[ -n "$want" ]]; then have="$(brewed "$1")" || return 1; fi
	if [[ -z "$want" || -z "$have" ]] || ! higher "$want" "$have"; then
		echo "skipped: Homebrew installs ncly here"
		return
	fi
	# A tag can have no release, and the tap gets a release some minutes after its tag. So the
	# formula decides, and a tap that lags or does not answer is not a failure: the next run asks again.
	offered="$(offered)"
	if [[ -z "$offered" ]]; then
		echo "waiting: the Homebrew tap gives no release of ncly, such as without a network"
		return
	fi
	if ! higher "$offered" "$have"; then
		echo "waiting: the Homebrew tap does not offer ncly $want yet"
		return
	fi
	HOMEBREW_NO_ENV_HINTS=1 brew upgrade pascalandy/tap/ncly
	now="$(brewed "$1")" || return 1
	if [[ -n "$now" ]] && higher "$now" "$have"; then
		echo "upgraded: Homebrew installs ncly $now here"
	else
		echo "waiting: Homebrew did not install ncly $offered yet"
	fi
}

bin="${XDG_BIN_HOME:-}"
[[ "$bin" == /* ]] || bin="$HOME/.local/bin"
# asked prints the folder that brew gives for $1, --prefix or --cellar. Without that folder,
# nothing says whether Homebrew holds ncly, and a build could shadow that ncly for good. So a brew
# that gives none fails the recipe, and the next run asks again.
asked() {
	local folder
	folder="$(brew "$1" 2>/dev/null)" || folder=""
	if [[ "$folder" != /* ]]; then
		echo "fleet-apply: brew $1 gave no folder, so nothing says whether Homebrew holds ncly" >&2
		return 1
	fi
	printf '%s\n' "$folder"
}
if [[ ! -e "$bin/ncly" ]] && command -v brew >/dev/null; then
	prefix="$(asked --prefix)" || exit 1
	cellar="$(asked --cellar)" || exit 1
	# The ncly of the prefix is the one of Homebrew when it is the same file as the ncly of a keg
	# in the Cellar, which the link of Homebrew makes it. A human can put another ncly there.
	kegs=""
	linked=""
	for keg in "$cellar"/ncly/*/bin/ncly; do
		if [[ -e "$keg" ]]; then kegs=1; fi
		if [[ "$prefix/bin/ncly" -ef "$keg" ]]; then linked=1; fi
	done
	if [[ -n "$linked" ]]; then
		follow "$prefix/bin/ncly"
		exit 0
	fi
	# A build would shadow another ncly in the prefix, and brew upgrade would not change it.
	if [[ -e "$prefix/bin/ncly" ]]; then
		echo "skipped: $prefix/bin holds a ncly that Homebrew did not install"
		exit 0
	fi
	# A failed upgrade can leave a keg of ncly without its link. A build would then shadow it.
	if [[ -n "$kegs" ]]; then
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

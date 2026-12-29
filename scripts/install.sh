#!/usr/bin/env bash
# install.sh builds ncly and the first-party providers for just install, or only the names that
# it gets: ncly, or the folder of a first-party provider, such as agent. ncly goes into
# $XDG_BIN_HOME or ~/.local/bin, and each provider into Nicely's data folder. It runs on macOS and
# Linux, with bash 3.2. scripts/install-test.sh proves it. See #375.
set -Eeuo pipefail
cd "${BASH_SOURCE[0]%/*}/.."
die() {
	echo "install: $*" >&2
	exit 1
}
[[ "${HOME:-}" == /* ]] || die "HOME must be an absolute path"
# A name is ncly, or the folder of a first-party provider that has a main in cmd/ncly-<slug>/.
valid="ncly"
for main in providers/*/cmd/ncly-*/; do
	source="${main%/cmd/*}"
	valid="$valid ${source##*/}"
done
for name in "$@"; do
	known=""
	for each in $valid; do
		if [[ "$name" == "$each" ]]; then known=1; fi
	done
	[[ -n "$known" ]] || die "unknown name \"$name\", choose from: $valid"
done
# chosen succeeds when the command line names $1, or names nothing.
picks=" $* "
chosen() {
	[[ "$picks" == "  " || "$picks" == *" $1 "* ]]
}
# An XDG variable counts only when it holds an absolute path, as Configuration in contract.md
# says. uv too reads XDG_BIN_HOME only when it holds an absolute path.
bin="${XDG_BIN_HOME:-}"
[[ "$bin" == /* ]] || bin="$HOME/.local/bin"
data="${XDG_DATA_HOME:-}"
[[ "$data" == /* ]] || data="$HOME/.local/share"
providers="$data/nicely/extensions"
# Every file is built in a staging folder beside its destination first, so a failed build
# keeps the previous install, and each move is a rename on the same file system.
stage_bin=""
stage=""
trap 'rm -rf ${stage_bin:+"$stage_bin"} ${stage:+"$stage"}' EXIT
if chosen ncly; then
	mkdir -p "$bin"
	stage_bin="$(mktemp -d "$bin/.ncly-install.XXXXXX")"
	go build -o "$stage_bin/ncly" ./cmd/ncly
fi
names=()
for main in providers/*/cmd/ncly-*/; do
	main="${main%/}"
	name="${main##*/}"
	source="${main%/cmd/*}"
	chosen "${source##*/}" || continue
	if [[ -z "$stage" ]]; then
		mkdir -p "$providers"
		stage="$(mktemp -d "$providers/.install.XXXXXX")"
	fi
	go build -o "$stage/$name" "./$main"
	cp "$source/manifest.toml" "$stage/$name.toml"
	cp -R "$source/locales" "$stage/$name.locales"
	if [[ -d "$source/skill" ]]; then cp -R "$source/skill" "$stage/$name.skill"; fi
	names+=("$name")
done
if [[ -n "$stage_bin" ]]; then
	mv -f "$stage_bin/ncly" "$bin/ncly"
	echo "installed $bin/ncly"
fi
# Undo only successful moves, in reverse order. A failed restore leaves
# the previous files in the stage and keeps the exit trap from deleting it.
publish() {
	local name="$1" file i lost="" count=0
	local -a sources targets
	if [[ -d "$providers/$name.toml" && ! -L "$providers/$name.toml" ]]; then
		die "$providers/$name.toml is a directory"
	fi
	for file in "$name.toml" "$name.locales" "$name.skill"; do
		if [[ -e "$providers/$file" || -L "$providers/$file" ]]; then
			sources[count]="$providers/$file"
			targets[count]="$stage/previous-$file"
			count=$((count + 1))
		fi
	done
	for file in "$name.toml" "$name.locales" "$name.skill" "$name"; do
		if [[ -e "$stage/$file" ]]; then
			sources[count]="$stage/$file"
			targets[count]="$providers/$file"
			count=$((count + 1))
		fi
	done
	for ((i = 0; i < count; i++)); do
		if ! mv -f "${sources[i]}" "${targets[i]}"; then
			while ((i > 0)); do
				i=$((i - 1))
				# mv would nest the backup inside a folder that failed to move.
				if [[ -e "${sources[i]}" || -L "${sources[i]}" ]]; then
					lost=1
				else
					mv -f "${targets[i]}" "${sources[i]}" || lost=1
				fi
			done
			if [[ -n "$lost" ]]; then
				lost="$stage"
				stage=""
				die "$lost keeps the previous files that could not go back"
			fi
			exit 1
		fi
	done
}

# bash 3.2 rejects an empty array under set -u without this form.
for name in ${names[@]+"${names[@]}"}; do
	publish "$name"
	echo "installed $providers/$name"
done
if [[ -n "$stage_bin" ]]; then
	case ":$PATH:" in
	*":$bin:"*) ;;
	*) echo "install: add $bin to PATH to run ncly" >&2 ;;
	esac
fi

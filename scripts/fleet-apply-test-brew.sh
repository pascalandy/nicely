# shellcheck shell=bash disable=SC2034,SC2154
# The stubs and the cases of a ncly from Homebrew alone, for fleet-apply-test.sh, which sources
# this file. fct_main of the test sets root, and its helpers run just fleet-apply.

# fct_stubs writes a brew whose upgrade installs the release of the tap, a curl that gives the
# formula of the tap, and a git that gives the tags of the test.
fct_stubs() {
	local real_git
	real_git="$(command -v git)"
	cat >"${root}/stub/brew" <<EOF
#!/usr/bin/env bash
case "\${1:-}" in
--prefix) echo "${root}/brew" ;;
--cellar) echo "${root}/brew/Cellar" ;;
*)
	echo "\$*" >>"${root}/brew-calls"
	[[ ! -e "${root}/brew-fails" ]] || exit 1
	[[ -e "${root}/brew-keeps" ]] || cp "${root}/tap-release" "${root}/brew-release"
	;;
esac
EOF
	cat >"${root}/stub/curl" <<EOF
#!/usr/bin/env bash
echo "read" >>"${root}/tap-reads"
[[ ! -e "${root}/tap-down" ]] || exit 6
release="\$(<"${root}/tap-release")"
printf 'class Ncly < Formula\n  url "https://example.com/owner/nicely/releases/download/%s/ncly_%s_source.tar.gz"\nend\n' "\${release}" "\${release#v}"
EOF
	cat >"${root}/stub/git" <<EOF
#!/usr/bin/env bash
if [[ "\${1:-}" == tag ]]; then
	cat "${root}/tags"
	exit 0
fi
exec "${real_git}" "\$@"
EOF
	chmod 755 "${root}/stub/brew" "${root}/stub/curl" "${root}/stub/git"
	: >"${root}/tags"
}

# fct_brewed <installed> <tap> puts a ncly of that version in Homebrew, and that release in its tap.
# The checkout gets tags up to v9.10.0, and each record of a call starts empty.
fct_brewed() {
	printf '%s\n' "${1}" >"${root}/brew-release"
	printf '%s\n' "${2}" >"${root}/tap-release"
	cat >"${root}/brew/bin/ncly" <<EOF
#!/usr/bin/env bash
[[ ! -e "${root}/ncly-fails" ]] || exit 65
echo "ncly \$(<"${root}/brew-release")"
EOF
	chmod 755 "${root}/brew/bin/ncly"
	printf '%s\n' v9.8.0 v9.10.0 v9.9.0 wip-1-before-rebase v9.11.0-rc1 >"${root}/tags"
	rm -f "${root}/brew-calls" "${root}/tap-reads" "${root}/brew-fails" "${root}/brew-keeps" "${root}/tap-down" "${root}/ncly-fails"
}

# fct_reads <count> requires that many reads of the formula of the tap.
fct_reads() {
	local count=0
	[[ ! -e "${root}/tap-reads" ]] || count="$(grep -c read "${root}/tap-reads")"
	[[ "${count}" == "${1}" ]] || fct_fail "the tap got ${count} reads, not ${1}"
}

# fct_upgrades <count> requires that many runs of brew upgrade, and no other change through brew.
fct_upgrades() {
	local calls=""
	[[ ! -e "${root}/brew-calls" ]] || calls="$(<"${root}/brew-calls")"
	case "${1}" in
	0) [[ -z "${calls}" ]] || fct_fail "brew got these calls: ${calls}" ;;
	1) [[ "${calls}" == "upgrade pascalandy/tap/ncly" ]] || fct_fail "brew got these calls: ${calls}" ;;
	esac
}

# fct_no_build fails when a build shadows the ncly from Homebrew, or when a commit is recorded.
fct_no_build() {
	[[ ! -e "${root}/bin/ncly" ]] || fct_fail "a build shadows the ncly from Homebrew"
	[[ ! -e "${root}/state/nicely/installed-commit" ]] || fct_fail "a run without an install recorded a commit"
}

# fct_brew_cases runs the cases of a machine whose ncly comes from Homebrew alone.
fct_brew_cases() {
	# A ncly from Homebrew alone stays alone at the highest release, and no commit is recorded.
	rm -r "${root:?}/bin" "${root:?}/state"
	fct_brewed v9.10.0 v9.10.0
	fct_apply "Homebrew alone" "skipped: Homebrew installs ncly here"
	fct_reads 0
	fct_upgrades 0
	fct_no_build

	# A higher release in the tap upgrades it. Release 9.10 is higher than 9.9, and a tag that is no release counts for nothing.
	fct_brewed v9.9.0 v9.10.0
	fct_apply "higher release" "upgraded: Homebrew installs ncly v9.10.0 here"
	fct_reads 1
	fct_upgrades 1
	fct_no_build

	# A tag without its release in the tap is no failure and runs no upgrade, and the next run asks the tap again.
	fct_brewed v9.9.0 v9.9.0
	fct_apply "tap without the release" "waiting: the Homebrew tap does not offer ncly v9.10.0 yet"
	fct_apply "tap without the release, next run" "waiting: the Homebrew tap does not offer ncly v9.10.0 yet"
	fct_reads 2
	fct_upgrades 0
	fct_no_build

	# A tap above the tags of the checkout gives its own release, and the line names that release.
	fct_brewed v9.9.0 v9.11.0
	fct_apply "tap above the tags" "upgraded: Homebrew installs ncly v9.11.0 here"
	fct_upgrades 1

	# A tap that does not answer is no failure, and runs no upgrade.
	fct_brewed v9.9.0 v9.10.0
	touch "${root}/tap-down"
	fct_apply "tap that does not answer" "waiting: the Homebrew tap gives no release of ncly, such as without a network"
	fct_reads 1
	fct_upgrades 0

	# A brew upgrade that succeeds and installs nothing, such as on an old copy of the tap, waits.
	fct_brewed v9.9.0 v9.10.0
	touch "${root}/brew-keeps"
	fct_apply "upgrade that installs nothing" "waiting: Homebrew did not install ncly v9.10.0 yet"
	fct_upgrades 1

	# A ncly above every tag of the checkout stays, such as in a checkout whose tags are old.
	fct_brewed v9.11.0 v9.11.0
	fct_apply "release above the tags" "skipped: Homebrew installs ncly here"
	fct_reads 0
	fct_upgrades 0

	# A ncly whose version is no release stays, because no release compares with it.
	fct_brewed v9.9.0+build v9.10.0
	fct_apply "version that is no release" "skipped: Homebrew installs ncly here"
	fct_reads 0
	fct_upgrades 0

	# A checkout without a release tag asks nothing, not even the version of ncly.
	fct_brewed v9.9.0 v9.10.0
	: >"${root}/tags"
	touch "${root}/ncly-fails"
	fct_apply "no release tag" "skipped: Homebrew installs ncly here"
	fct_reads 0
	fct_upgrades 0

	# A failed brew upgrade fails the recipe, so fleet-pull reports it.
	fct_brewed v9.9.0 v9.10.0
	touch "${root}/brew-fails"
	fct_run "failed upgrade"
	[[ "${status}" != 0 ]] || fct_fail "just fleet-apply exited 0 after a failed brew upgrade"
	fct_upgrades 1
	fct_no_build

	# A ncly that Homebrew holds without its link fails the recipe, and no build takes its place.
	fct_brewed v9.9.0 v9.10.0
	mkdir -p "${root}/brew/Cellar/ncly"
	rm "${root}/brew/bin/ncly"
	fct_run "Homebrew without its link"
	[[ "${status}" != 0 ]] || fct_fail "just fleet-apply exited 0 with no link to the ncly of Homebrew"
	grep -q "run brew link ncly" "${root}/output" || fct_fail "the output does not say to run brew link ncly"
	fct_upgrades 0
	fct_no_build
}

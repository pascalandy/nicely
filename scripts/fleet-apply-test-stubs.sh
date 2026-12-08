# shellcheck shell=bash disable=SC2034,SC2154
# The stubs of brew, curl, and git, and the checks of their records, for fleet-apply-test.sh, which
# sources this file. fct_main of the test sets root.

# fct_stubs writes a brew whose upgrade installs the release of the tap, a curl that gives the
# formula of the tap for its real address only, and a git that gives the tags of the test. The
# formula holds a second url line of another project, which names a higher release.
fct_stubs() {
	local real_git
	real_git="$(command -v git)"
	cat >"${root}/stub/brew" <<EOF
#!/usr/bin/env bash
case "\${1:-}" in
--prefix)
	[[ ! -e "${root}/prefix-fails" ]] || exit 2
	echo "${root}/brew"
	;;
--cellar)
	[[ ! -e "${root}/cellar-fails" ]] || exit 2
	echo "${root}/brew/Cellar"
	;;
*)
	echo "\$*" >>"${root}/brew-calls"
	[[ ! -e "${root}/brew-fails" ]] || exit 1
	[[ -e "${root}/brew-keeps" ]] || cp "${root}/tap-release" "${root}/brew-release"
	;;
esac
EOF
	cat >"${root}/stub/curl" <<EOF
#!/usr/bin/env bash
for address in "\$@"; do :; done
[[ "\${address}" == "https://raw.githubusercontent.com/pascalandy/homebrew-tap/main/Formula/ncly.rb" ]] || exit 22
echo "read" >>"${root}/tap-reads"
[[ ! -e "${root}/tap-down" ]] || exit 6
release="\$(<"${root}/tap-release")"
printf 'class Ncly < Formula\n  url "https://github.com/pascalandy/nicely/releases/download/%s/ncly_%s_source.tar.gz"\n' "\${release}" "\${release#v}"
printf '  url "https://example.com/owner/other/releases/download/v99.0.0/other.tar.gz"\nend\n'
[[ ! -e "${root}/tap-cut" ]] || exit 18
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

# fct_brewed <installed> <tap> puts a ncly of that version in Homebrew, as a keg in the Cellar and
# its link in the prefix, and that release in its tap. The checkout gets releases up to v9.10.0
# and three tags that are no release, and each record of a call starts empty.
fct_brewed() {
	printf '%s\n' "${1}" >"${root}/brew-release"
	printf '%s\n' "${2}" >"${root}/tap-release"
	mkdir -p "${root}/brew/Cellar/ncly/9.9.0/bin"
	cat >"${root}/brew/Cellar/ncly/9.9.0/bin/ncly" <<EOF
#!/usr/bin/env bash
echo "probe" >>"${root}/ncly-probes"
[[ ! -e "${root}/ncly-fails" ]] || exit 65
[[ ! -e "${root}/ncly-fails-later" || "\$(grep -c probe "${root}/ncly-probes")" == 1 ]] || exit 65
echo "ncly \$(<"${root}/brew-release")"
EOF
	chmod 755 "${root}/brew/Cellar/ncly/9.9.0/bin/ncly"
	rm -f "${root}/brew/bin/ncly"
	ln -s ../Cellar/ncly/9.9.0/bin/ncly "${root}/brew/bin/ncly"
	printf '%s\n' v9.8.0 v9.10.0 v9.9.0 wip-1-before-rebase v9.11.0-rc1 v09.12.0 >"${root}/tags"
	rm -f "${root}/brew-calls" "${root}/tap-reads" "${root}/ncly-probes" "${root}/brew-fails" "${root}/brew-keeps" "${root}/tap-down" "${root}/tap-cut" "${root}/ncly-fails" "${root}/ncly-fails-later"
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

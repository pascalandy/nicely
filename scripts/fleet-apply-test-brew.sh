# shellcheck shell=bash disable=SC2034,SC2154
# The cases of a ncly from Homebrew alone, for fleet-apply-test.sh, which sources this file after
# fleet-apply-test-stubs.sh. fct_main of the test sets root, and its helpers run just fleet-apply.

# fct_brew_cases <head> runs the cases of a machine whose ncly comes from Homebrew alone.
fct_brew_cases() {
	local head="${1}"

	# A ncly from Homebrew alone stays alone at the highest release, and no commit is recorded.
	rm -r "${root:?}/bin" "${root:?}/state"
	fct_brewed v9.10.0 v9.10.0
	fct_apply "Homebrew alone" "skipped: Homebrew installs ncly here"
	fct_reads 0
	fct_upgrades 0
	fct_no_build

	# A higher release in the tap upgrades it. Release 9.10 is higher than 9.9, and a tag that is no
	# release counts for nothing, and neither does the url of another project in the formula.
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

	# A download that stops before its end gives no release, even when it holds the url line.
	fct_brewed v9.9.0 v9.10.0
	touch "${root}/tap-cut"
	fct_apply "download that stops" "waiting: the Homebrew tap gives no release of ncly, such as without a network"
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
	[[ ! -e "${root}/ncly-probes" ]] || fct_fail "the run asked ncly for its version"
	fct_reads 0
	fct_upgrades 0

	# A ncly that does not run fails the recipe when a release tag asks for its version.
	fct_brewed v9.9.0 v9.10.0
	touch "${root}/ncly-fails"
	fct_run "ncly that does not run"
	[[ "${status}" != 0 ]] || fct_fail "just fleet-apply exited 0 with a ncly that does not run"
	grep -q -- "--version failed" "${root}/output" || fct_fail "the output does not name the failed command"
	fct_reads 0
	fct_upgrades 0

	# A failed brew upgrade fails the recipe, so fleet-pull reports it.
	fct_brewed v9.9.0 v9.10.0
	touch "${root}/brew-fails"
	fct_run "failed upgrade"
	[[ "${status}" != 0 ]] || fct_fail "just fleet-apply exited 0 after a failed brew upgrade"
	fct_upgrades 1
	fct_no_build

	# A ncly that does not run after its upgrade fails the recipe, and no line says that it waits.
	fct_brewed v9.9.0 v9.10.0
	touch "${root}/ncly-fails-later"
	fct_run "ncly that does not run after its upgrade"
	[[ "${status}" != 0 ]] || fct_fail "just fleet-apply exited 0 with a ncly that does not run after its upgrade"
	! grep -q -E "^(upgraded|waiting|skipped)" "${root}/output" || fct_fail "the output gives a result line: $(<"${root}/output")"
	fct_upgrades 1

	# A ncly that Homebrew holds without its link fails the recipe, and no build takes its place.
	fct_brewed v9.9.0 v9.10.0
	rm "${root}/brew/bin/ncly"
	fct_run "Homebrew without its link"
	[[ "${status}" != 0 ]] || fct_fail "just fleet-apply exited 0 with no link to the ncly of Homebrew"
	grep -q "run brew link ncly" "${root}/output" || fct_fail "the output does not say to run brew link ncly"
	fct_upgrades 0
	fct_no_build

	# A ncly that a human put in the prefix is not the link of Homebrew, even beside a keg: it stays,
	# and no upgrade and no build run.
	cp "${root}/brew/Cellar/ncly/9.9.0/bin/ncly" "${root}/brew/bin/ncly"
	fct_apply "ncly of a human beside a keg" "skipped: ${root}/brew/bin holds a ncly that Homebrew did not install"
	fct_reads 0
	fct_upgrades 0
	fct_no_build

	# The same ncly stays when the Cellar holds no keg.
	rm -r "${root:?}/brew/Cellar/ncly/9.9.0"
	fct_apply "ncly that Homebrew did not install" "skipped: ${root}/brew/bin holds a ncly that Homebrew did not install"
	fct_reads 0
	fct_upgrades 0
	fct_no_build

	# A Cellar folder that holds no ncly is no install, so the build runs.
	rm "${root}/brew/bin/ncly"
	fct_apply "empty Cellar folder" "installed ${head:0:8}"

	# A brew that gives no prefix fails the recipe, because a build could shadow a ncly of Homebrew.
	rm -r "${root:?}/bin" "${root:?}/state"
	touch "${root}/prefix-fails"
	fct_run "brew without a prefix"
	[[ "${status}" != 0 ]] || fct_fail "just fleet-apply exited 0 with a brew that gives no prefix"
	grep -q "brew --prefix gave no folder" "${root}/output" || fct_fail "the output does not name the failed command"
	fct_no_build

	# A brew that gives no Cellar fails the recipe too, because the Cellar can hold a ncly without its link.
	rm "${root}/prefix-fails"
	touch "${root}/cellar-fails"
	fct_run "brew without a Cellar"
	[[ "${status}" != 0 ]] || fct_fail "just fleet-apply exited 0 with a brew that gives no Cellar"
	grep -q "brew --cellar gave no folder" "${root}/output" || fct_fail "the output does not name the failed command"
	fct_no_build
}

#!/usr/bin/env bash
# Sourced by template-test.sh to exercise target-version updates. template-bootstrap-test.sh
# uses its helpers for the old-recipe bootstrap.

# fct_copy_source copies this checkout into the source $1. When $1 already
# holds an old tag, its tracked files go first, so a file that this checkout
# moved or removed leaves the next revision too.
fct_copy_source() {
	local file
	if [[ -d "${1}/.git" ]]; then
		while IFS= read -r -d '' file; do
			rm -f -- "${1}/${file}"
		done < <(git -C "${1}" ls-files -z)
	fi
	git -C "${root}" ls-files --cached --others --exclude-standard -z |
		tar -C "${root}" -cf - --null -T - | tar -C "${1}" -xf -
}

# Publish a scratch tag to the file proxy, without touching the user's module cache.
# An old tag keeps the fixture modules in another folder of testdata/, so they
# are left out under any folder of testdata/.
fct_proxy_revision() {
	local src="${1}" version="${2}" proxy="${3}"
	git -C "${src}" show "${version}:go.mod" >"${proxy}/${version}.mod"
	printf '{"Version":"%s","Time":"2000-01-01T00:00:00Z"}\n' "${version}" >"${proxy}/${version}.info"
	git -C "${src}" archive --format=zip --prefix="github.com/pascalandy/nicely@${version}/" "${version}" -- . ':!tools' ':(exclude,glob)testdata/*/standalone/**' ':(exclude,glob)testdata/*/standalone-named/**' >"${proxy}/${version}.zip"
	printf '%s\n' "${version}" >>"${proxy}/list"
}

# Run the bootstrap exactly as the bundled skill documents it.
fct_bootstrap() {
	local version="${1}" mode="${2:-}" command status=0
	command="$(sed -n '/^go -C .* update VERSION /p' "${root}/extensions/skill/nicely-extensions/SKILL.md")"
	[[ -n "${command}" && "${command}" != *$'\n'* ]] || fct_fail 'the skill must document one bootstrap command'
	command="${command//VERSION/${version}}"
	(cd "${repo}" && bash -c "${command}${mode:+ --continue}") >"${scratch}/update.out" 2>&1 || status=$?
	return "${status}"
}

fct_test_update() {
	local src="${1}" repo="${2}" scratch="${3}" root="${4}" status dependency lipgloss
	fct_edit "${repo}/vision.md" "" "Author's note: kept through each update."
	fct_edit "${repo}/AGENTS.md" "# AGENTS.md" "# AGENTS.md of the author"
	if [[ -z "$(sed -n '/^\[/q; /^name = /p' "${repo}/manifest.toml")" ]]; then
		sed '/^name:/d' "${repo}/.copier-answers.yml" >"${repo}/answers.new"
		mv "${repo}/answers.new" "${repo}/.copier-answers.yml"
	fi
	# The author's direct dependency and unrelated replacement survive the update.
	mkdir "${repo}/internal/words"
	printf 'package words\n\nimport _ "golang.org/x/text/language"\n' >"${repo}/internal/words/words.go"
	go -C "${repo}" mod tidy
	dependency="$(grep -E '^[[:space:]]golang\.org/x/text v[^ ]+$' "${repo}/go.mod")" ||
		fct_fail 'go mod tidy does not require golang.org/x/text directly'
	lipgloss="$(grep '^replace charm.land/lipgloss/v2 ' "${root}/go.mod")" ||
		fct_fail 'Nicely no longer replaces Lip Gloss: revise this replacement case'
	go -C "${repo}" mod edit -replace "charm.land/lipgloss/v2=$(go -C "${repo}" list -m -f '{{.Dir}}' charm.land/lipgloss/v2)"
	go -C "${repo}" mod edit -replace example.com/author=example.com/author@v1.0.0
	mkdir "${scratch}/nicely-v0.0.1"
	{
		cat "${root}/go.mod"
		printf 'replace example.com/dropped => example.com/dropped v1.0.0\n'
	} >"${scratch}/nicely-v0.0.1/go.mod"
	printf 'replace github.com/pascalandy/nicely v0.0.1 => "%s"\nreplace example.com/dropped => example.com/dropped v1.0.0\n' "${scratch}/nicely-v0.0.1" >>"${repo}/go.mod"
	fct_commit customized
	fct_edit "${src}/template/AGENTS.md.jinja" "" "This line comes from template v0.0.2."
	fct_revision v0.0.2
	fct_update v0.0.2 || {
		cat "${scratch}/update.out" >&2
		fct_fail 'just update v0.0.2 failed'
	}
	fct_said 'go test -count=1 ./...'
	fct_has "${repo}/vision.md" "Author's note: kept through each update."
	fct_has "${repo}/AGENTS.md" '# AGENTS.md of the author'
	fct_has "${repo}/AGENTS.md" 'This line comes from template v0.0.2.'
	fct_has "${repo}/.copier-answers.yml" '_commit: v0.0.2'
	fct_revision_links "${repo}" v0.0.2
	fct_has "${repo}/go.mod" "${dependency}"
	[[ "$(go -C "${repo}" list -m -f '{{.Version}}' github.com/pascalandy/nicely)" == v0.0.2 ]] || fct_fail 'the SDK pin did not move'
	fct_has "${repo}/go.mod" "replace github.com/pascalandy/nicely => ${root}"
	fct_has "${repo}/go.mod" "${lipgloss}"
	fct_has "${repo}/go.mod" 'replace example.com/author => example.com/author v1.0.0'
	if grep -qF example.com/dropped "${repo}/go.mod"; then fct_fail 'update kept a replacement that Nicely dropped'; fi
	fct_commit 'updated to v0.0.2'

	# Copier changes the same line as the author. No dependency file can change before resolution.
	fct_edit "${repo}/AGENTS.md" 'This line comes from template v0.0.2.' 'The author rewrote this line.'
	fct_commit rewritten
	fct_edit "${src}/template/AGENTS.md.jinja" 'This line comes from template v0.0.2.' 'Template v0.0.3 rewrote this line.'
	fct_revision v0.0.3
	cp "${repo}/go.mod" "${scratch}/before.mod"
	cp "${repo}/go.sum" "${scratch}/before.sum"
	status=0
	fct_update v0.0.3 || status=$?
	[[ "${status}" == 1 ]] || fct_fail "just update exits ${status} on a conflict, want 1"
	cmp "${scratch}/before.mod" "${repo}/go.mod" || fct_fail 'update changed go.mod on a conflict'
	cmp "${scratch}/before.sum" "${repo}/go.sum" || fct_fail 'update changed go.sum on a conflict'
	fct_has "${repo}/AGENTS.md" '<<<<<<< before updating'
	fct_said '  AGENTS.md'
	grep -q -- '--continue$' "${scratch}/update.out" || fct_fail 'update printed no continuation command'
	status=0
	fct_update v0.0.3 || status=$?
	[[ "${status}" == 1 ]] || fct_fail 'update accepted a dirty tree'
	fct_said 'update: the update needs a clean Git tree. Commit your changes, then run just update v0.0.3 again'
	# The scratch repository alone returns to its committed state for the Copier failure case.
	git -C "${repo}" reset -q --hard
	status=0
	# The target module exists, but this Copier source lacks its tag.
	git -C "${src}" tag -d v0.0.3 >/dev/null
	fct_update v0.0.3 || status=$?
	[[ "${status}" == 1 ]] || fct_fail 'update accepted a missing Copier tag'
	fct_said "  git restore --source=$(git -C "${repo}" rev-parse HEAD) --staged --worktree -- ."
	grep -q 'run ./sdk/extensionrepo/cmd/extensionrepo update v0.0.3 ' "${scratch}/update.out" || fct_fail 'Copier failure printed no bootstrap retry'
}

#!/usr/bin/env bash
# Sourced by template-test.sh to exercise the old-recipe bootstrap. It uses the update helpers
# of template-update-test.sh.
# shellcheck disable=SC2154 # fct_main sets root in template-test.sh.

fct_test_bootstrap() {
	local scratch="${1}" src="${1}/source" repo version=v0.99.0 status recovery copier
	shift
	copier=("$@")
	mkdir -p "${src}"
	# The old render uses the authentic v0.23.2 template, including its copied updater.
	git -C "${root}" archive v0.23.2 | tar -C "${src}" -xf -
	git -C "${src}" init -q
	fct_revision v0.23.2
	repo="${scratch}/untouched old render"
	"${copier[@]}" copy --quiet --vcs-ref v0.23.2 --defaults --data domain=probe --data module=example.com/ncly-probe "${src}" "${repo}"
	git -C "${repo}" init -q
	fct_commit 'untouched v0.23.2 render'
	# Only the source advances. Nothing in the rendered repository changes before bootstrap.
	fct_copy_source "${src}"
	printf '\nreplace example.com/target => example.com/target v1.0.0\n' >>"${src}/go.mod"
	fct_revision "${version}"
	fct_bootstrap "${version}" || {
		cat "${scratch}/update.out" >&2
		fct_fail 'the untouched v0.23.2 bootstrap failed'
	}
	fct_has "${repo}/.copier-answers.yml" "_commit: ${version}"
	fct_has "${repo}/go.mod" 'replace example.com/target => example.com/target v1.0.0'
	[[ "$(go -C "${repo}" list -m -f '{{.Version}}' github.com/pascalandy/nicely)" == "${version}" ]] || fct_fail 'bootstrap did not move the SDK pin'
	fct_said 'go test -count=1 ./...'
	printf 'untouched v0.23.2 bootstrap passes through target %s and reconciles replacements\n' "${version}"

	# A second old render plants a real Copier conflict before the same bootstrap.
	repo="${scratch}/conflicted old render"
	"${copier[@]}" copy --quiet --vcs-ref v0.23.2 --defaults --data domain=probe --data module=example.com/ncly-probe "${src}" "${repo}"
	fct_edit "${repo}/AGENTS.md" '# AGENTS.md' '# AGENTS.md of the author'
	git -C "${repo}" init -q
	fct_commit 'author edits on v0.23.2'
	fct_edit "${src}/template/AGENTS.md.jinja" '# AGENTS.md' '# AGENTS.md of the target'
	version=v0.99.1
	fct_revision "${version}"
	cp "${repo}/go.mod" "${scratch}/before.mod"
	status=0
	fct_bootstrap "${version}" || status=$?
	[[ "${status}" == 1 ]] || fct_fail "bootstrap exits ${status} on a Copier conflict, want 1"
	fct_said '  AGENTS.md'
	cmp "${scratch}/before.mod" "${repo}/go.mod" || fct_fail 'bootstrap changed dependencies before conflict resolution'
	recovery="$(sed -n '/^  go -C /s/^  //p' "${scratch}/update.out")"
	[[ "${recovery}" == *' --continue' ]] || fct_fail 'bootstrap printed no continuation command'
	# Markers still count after staging removes the unmerged index entries.
	git -C "${repo}" add AGENTS.md
	status=0
	(cd "${repo}" && bash -c "${recovery}") >"${scratch}/update.out" 2>&1 || status=$?
	[[ "${status}" == 1 ]] || fct_fail 'continuation accepted staged conflict markers'
	fct_said '  AGENTS.md'
	fct_edit "${repo}/AGENTS.md" '<<<<<<< before updating' ''
	fct_edit "${repo}/AGENTS.md" '=======' ''
	fct_edit "${repo}/AGENTS.md" '>>>>>>> after updating' ''
	git -C "${repo}" add AGENTS.md
	printf 'unresolved\n' >"${repo}/AGENTS.md.rej"
	status=0
	(cd "${repo}" && bash -c "${recovery}") >"${scratch}/update.out" 2>&1 || status=$?
	[[ "${status}" == 1 ]] || fct_fail 'continuation accepted a .rej file'
	fct_said '  AGENTS.md.rej'
	mv "${repo}/AGENTS.md.rej" "${scratch}/resolved.rej"
	(cd "${repo}" && bash -c "${recovery}") >"${scratch}/update.out" 2>&1 || {
		cat "${scratch}/update.out" >&2
		fct_fail 'the printed continuation command failed'
	}
	fct_has "${repo}/.copier-answers.yml" "_commit: ${version}"
	fct_has "${repo}/go.mod" 'replace example.com/target => example.com/target v1.0.0'
	[[ "$(go -C "${repo}" list -m -f '{{.Version}}' github.com/pascalandy/nicely)" == "${version}" ]] || fct_fail 'continuation did not move the SDK pin'
	fct_said 'go test -count=1 ./...'
	printf 'v0.23.2 bootstrap recovers from Copier conflict, staged markers, and .rej through target %s\n' "${version}"
}

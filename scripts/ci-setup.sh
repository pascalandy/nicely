#!/usr/bin/env bash
# ci-setup.sh installs the tools of a check job on a hosted runner, for .github/actions/setup.
#
#   ci-setup.sh integration   the tools of the integration tests, ShellCheck, and shfmt
#   ci-setup.sh security      the secret scanner
#
# It lives here because actionlint does not run ShellCheck on the scripts of a composite action.
set -Eeuo pipefail

fct_integration() {
	# Hosted runners failed DNS for Ubuntu's hosts, and one mirror can fail too.
	# apt's own fallback between the mirrors of one list can hang, so the list
	# holds one mirror at a time. The Azure mirror of the image is the nearest.
	packages=(ruby sqlite3 dbus gnome-keyring ripgrep)
	apt_options=(-o Acquire::Retries=3 -o Acquire::http::Timeout=30 -o Acquire::https::Timeout=30)
	# Only the Ubuntu sources read the mirror list. apt reads them alone, so that
	# another source, such as packages.microsoft.com, cannot fail a mirror.
	ubuntu_sources=/etc/apt/sources.list.d/ubuntu.sources
	if ! grep -q 'mirror+file:/etc/apt/apt-mirrors.txt' "${ubuntu_sources}"; then
		echo "apt: ${ubuntu_sources} does not read /etc/apt/apt-mirrors.txt" >&2
		exit 1
	fi
	apt_options+=(-o "Dir::Etc::SourceList=${ubuntu_sources}" -o Dir::Etc::SourceParts=- -o APT::Get::List-Cleanup=0)
	fetched=""
	for mirror in \
		'http://azure.archive.ubuntu.com/ubuntu/' \
		'https://mirror.csclub.uwaterloo.ca/ubuntu/' \
		'https://mirrors.mit.edu/ubuntu/' \
		'https://mirrors.edge.kernel.org/ubuntu/'; do
		printf '%s\n' "${mirror}" | sudo tee /etc/apt/apt-mirrors.txt >/dev/null
		# A failed index leaves the stale one of the image, whose packages the
		# mirrors may no longer keep. The mirror must also serve the packages.
		if sudo timeout --kill-after=10 120 apt-get update "${apt_options[@]}" 2>&1 |
			tee "${RUNNER_TEMP}/apt-update.log" &&
			! grep -q 'Failed to fetch' "${RUNNER_TEMP}/apt-update.log" &&
			sudo timeout --kill-after=10 180 apt-get install --yes --download-only "${apt_options[@]}" "${packages[@]}"; then
			fetched="${mirror}"
			break
		fi
		echo "apt: ${mirror} failed, trying the next mirror" >&2
	done
	if [[ -z "${fetched}" ]]; then
		echo 'apt: every Ubuntu mirror failed' >&2
		exit 1
	fi
	sudo apt-get install --yes --no-download "${apt_options[@]}" "${packages[@]}"
	# Ubuntu's ShellCheck and shfmt lag behind the versions on the maintainers' machines, so pin those
	curl --fail --silent --show-error --location \
		https://github.com/koalaman/shellcheck/releases/download/v0.11.0/shellcheck-v0.11.0.linux.x86_64.tar.xz \
		--output "${RUNNER_TEMP}/shellcheck.tar.xz"
	printf '8c3be12b05d5c177a04c29e3c78ce89ac86f1595681cab149b65b97c4e227198  %s\n' "${RUNNER_TEMP}/shellcheck.tar.xz" | sha256sum --check
	curl --fail --silent --show-error --location \
		https://github.com/mvdan/sh/releases/download/v3.13.1/shfmt_v3.13.1_linux_amd64 \
		--output "${RUNNER_TEMP}/shfmt"
	printf 'fb096c5d1ac6beabbdbaa2874d025badb03ee07929f0c9ff67563ce8c75398b1  %s\n' "${RUNNER_TEMP}/shfmt" | sha256sum --check
	mkdir -p "${RUNNER_TEMP}/check-bin"
	tar -xJf "${RUNNER_TEMP}/shellcheck.tar.xz" -C "${RUNNER_TEMP}/check-bin" --strip-components=1 shellcheck-v0.11.0/shellcheck
	install -m 755 "${RUNNER_TEMP}/shfmt" "${RUNNER_TEMP}/check-bin/shfmt"
	printf '%s\n' "${RUNNER_TEMP}/check-bin" >>"${GITHUB_PATH}"
}

fct_security() {
	curl --fail --silent --show-error --location \
		https://github.com/gitleaks/gitleaks/releases/download/v8.30.1/gitleaks_8.30.1_linux_x64.tar.gz \
		--output "${RUNNER_TEMP}/gitleaks.tar.gz"
	printf '551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb  %s\n' "${RUNNER_TEMP}/gitleaks.tar.gz" | sha256sum --check
	mkdir -p "${RUNNER_TEMP}/security-bin"
	tar -xzf "${RUNNER_TEMP}/gitleaks.tar.gz" -C "${RUNNER_TEMP}/security-bin" gitleaks
	printf '%s\n' "${RUNNER_TEMP}/security-bin" >>"${GITHUB_PATH}"
}

case "${1:-}" in
integration | security) "fct_${1}" ;;
*)
	echo "usage: ci-setup.sh integration|security" >&2
	exit 2
	;;
esac

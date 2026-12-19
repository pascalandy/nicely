set shell := ["bash", "-euo", "pipefail", "-c"]

# Shebang recipes need a writable folder in the Codex sandbox. See #79.
set tempdir := "/tmp"

go-tools := 'GOTOOLCHAIN="$(go -C "' + justfile_directory() + '/tools" env GOVERSION)" go tool -modfile="' + justfile_directory() + '/tools/go.mod"'
golangci := go-tools + " golangci-lint"

# Each fixture provider repository of the test kit is a Go module of its own, which ./... skips.
standalone := "testdata/providers/standalone testdata/providers/standalone-named"

# List the recipes
default:
    @just --list

# Show rule index counts by enforcer
[group('plan')]
status:
    @go -C tools run ./cmd/plan status "{{ justfile_directory() }}"

# Print the documentation inventory, startup budget, and doc-truth status
[group('checks')]
docs-audit:
    @go -C tools run ./cmd/plan audit "{{ justfile_directory() }}"

# Build ncly into $XDG_BIN_HOME or ~/.local/bin and the first-party providers into Nicely's data folder, or only the given names, such as ncly agent
[positional-arguments]
install *names:
    @exec bash scripts/install.sh "$@"

# Check provider records offline with just distill check <tool|--all>
[group('checks')]
[positional-arguments]
distill +args:
    @exec go -C tools run ./cmd/distill "$@"

# Check affected packages, with full fallback for unknown inputs; --plan explains the selection
[group('checks')]
[positional-arguments]
check *flags:
    @exec bash scripts/check-affected.sh --keep-going --jobs 3 "$@"

# Alias of the affected tier
[group('checks')]
[positional-arguments]
check-fast *flags:
    @just check "$@"

# Run all checks in order, including every nested suite
[group('checks')]
[positional-arguments]
check-full *flags:
    @exec bash scripts/check-affected.sh --full "$@"

# Run affected tests; unknown inputs run the complete test recipe
[group('checks')]
[positional-arguments]
test-fast *flags:
    @just check --phase test "$@"

# Run just check on each layer of a stack, bottom to top, as origin holds it
[group('checks')]
[positional-arguments]
check-layers *branches:
    @exec bash scripts/check-layers.sh "$@"

# Check this host for a UAT, and the given fixture folders, without changing anything
[group('checks')]
[positional-arguments]
preflight *fixtures:
    @exec bash scripts/preflight.sh "$@"

# Build ncly into a scratch folder for the verify-nicely skill, or run one of its steps
[group('checks')]
[positional-arguments]
[no-exit-message]
verify *args:
    @bash .agents/skills/verify-nicely/scripts/verify.sh "$@"

# Run testscript scenarios by exact name, each N times: just scenario <name>|<group>/<name>... [--count N]
[group('checks')]
[positional-arguments]
scenario *args:
    @bash scripts/scenario.sh "$@"

# Run the Go tests, the testscript scenarios, and the tests of the scripts
[group('checks')]
test *args:
    #!/usr/bin/env bash
    set -Eeuo pipefail
    # A hook or a caller can export GIT_DIR. Fixture commits must see a normal repository.
    while IFS= read -r git_variable; do unset "${git_variable}"; done < <(git rev-parse --local-env-vars)
    # ./... skips testdata/, so the Go fixture providers are named.
    go test ./... ./testdata/providers/... {{ args }}
    # Its test kit builds ncly, whose source the test cache of the fixture never rechecks.
    for dir in {{ standalone }}; do go -C "$dir" test -count=1 ./... {{ args }}; done
    # Tools tests read files outside their module and run uncached.
    (cd tools && go test -count=1 ./cmd/... {{ args }})
    bash scripts/release-check-test.sh
    bash scripts/release-verify-test.sh
    bash scripts/test-hook-env.sh
    bash scripts/check-layers-test.sh
    bash scripts/signoff-test.sh
    bash scripts/check-test.sh
    bash scripts/preflight-test.sh
    bash scripts/scenario-test.sh
    bash scripts/install-test.sh
    bash scripts/fleet-apply-test.sh

# Run the tools tests that read documentation
[group('checks')]
test-docs:
    #!/usr/bin/env bash
    set -Eeuo pipefail
    while IFS= read -r git_variable; do unset "${git_variable}"; done < <(git rev-parse --local-env-vars)
    # Tools tests read files outside their module and run uncached.
    cd tools && go test -count=1 ./cmd/...

# Check the TLA+ models of verification/tlc.json with the pinned TLC, then write their record. A local jar needs the pinned SHA-256 too
[group('checks')]
verify-models jar="":
    go run ./sdk/providerrepo/cmd/providerrepo verify-models {{ if jar == "" { "" } else { quote(join(invocation_directory(), jar)) } }}

# Render the provider template and check the rendered repository
[group('checks')]
template:
    bash scripts/template-test.sh

# Run the Go tests of sdk and internal under the race detector, without the scenarios
[group('checks')]
race:
    go test -race ./sdk/... ./internal/...

# Check transcript, template and Verify Python with ruff; transcript also gets pyright and pytest
[group('checks')]
python:
    #!/usr/bin/env bash
    set -Eeuo pipefail
    # pyright resolves a sibling module only from the engine folder. Its pyrightconfig.json makes
    # that folder the root of pyright, which otherwise takes the first parent with a pyproject.toml,
    # such as a home folder, and checks all of it.
    cd providers/transcript/python
    uv tool run ruff@0.16.9 check --isolated . ../../../template/worker ../../../.agents/skills/verify-nicely/scripts/cleanup-stress.py
    uv tool run ruff@0.16.9 format --isolated --check . ../../../template/worker ../../../.agents/skills/verify-nicely/scripts/cleanup-stress.py
    requirements="$(mktemp)"
    trap 'rm -f "$requirements"' EXIT
    uv export --quiet --no-hashes --script transcript.py > "$requirements"
    # The header pins the runtime packages; this recipe pins only the tools. pyright reads the tests, so it needs pytest.
    # The nodejs extra brings its own Node.js. Without Node on PATH, the nodeenv fallback fails on the alpha versions of Node 27.
    uv tool run --with-requirements "$requirements" --with pytest==9.1.1 'pyright[nodejs]@1.1.414'
    uv tool run --with-requirements "$requirements" --with pytest-xdist==3.8.0 pytest@9.1.1 -n auto

# Lint the Go code, and run the analyzers of sdk/analysis
[group('checks')]
lint:
    {{ golangci }} run ./... ./testdata/providers/...
    for dir in {{ standalone }}; do (cd "$dir" && {{ golangci }} run ./...); done
    cd tools && go tool golangci-lint run ./cmd/...
    go vet -vettool="$(go tool -n nicelyvet)" ./... ./testdata/providers/...
    vettool="$(go tool -n nicelyvet)"; for dir in {{ standalone }}; do (cd "$dir" && go vet -vettool="$vettool" ./...); done

# Fail when a Go file needs formatting
[group('checks')]
fmt-check:
    {{ golangci }} fmt --diff ./... ./testdata/providers/...
    for dir in {{ standalone }}; do (cd "$dir" && {{ golangci }} fmt --diff); done
    cd tools && go tool golangci-lint fmt --diff

# Check the shell scripts, those of the skills too, and the GitHub workflows, the template's too
[group('checks')]
release-lint:
    shellcheck scripts/*.sh .agents/skills/*/scripts/*.sh
    shfmt -d scripts/*.sh .agents/skills/*/scripts/*.sh
    {{ go-tools }} actionlint
    {{ go-tools }} actionlint template/.github/workflows/check.yml

# Build and inspect a local release without publishing
[group('checks')]
release-check version:
    bash scripts/release-check.sh {{ quote(version) }}

# Write one version's GitHub release notes from the previous tag to HEAD
[group('release')]
[positional-arguments]
changelog version previous="":
    @exec bash scripts/changelog.sh "$@"

# Check a published release and the formula of the Homebrew tap, without changing either
[group('checks')]
release-verify version:
    bash scripts/release-verify.sh {{ quote(version) }}

# Fail when go.mod or tools/go.mod needs tidying
[group('checks')]
tidy-check:
    go mod tidy -diff
    for dir in {{ standalone }}; do go -C "$dir" mod tidy -diff; done
    cd tools && go mod tidy -diff

# Scan the whole history for keys, home folders, and private addresses
[group('checks')]
gitleaks:
    gitleaks git --no-banner --redact --log-level warn

# Refuse a change that grows a file past its size or adds a sentence over 25 words
[group('checks')]
limits *args:
    @go -C tools run ./cmd/plan limits "{{ justfile_directory() }}" {{ args }}

# Check the tool graph, then count its tools by status, kind, and install chain, or print the install chain of one tool
[group('checks')]
[positional-arguments]
tool-graph *tool:
    @go -C tools run ./cmd/toolgraph show "{{ justfile_directory() }}" "$@"

# Compare the GitHub issues of the tool graph with the graph and change nothing, or update them with --write. --diff prints the lines
[positional-arguments]
tool-issues *flags:
    @go -C tools run ./cmd/toolgraph issues "{{ justfile_directory() }}" "$@"

# Scan the staged changes, as the pre-commit hook does
[group('checks')]
gitleaks-staged:
    gitleaks git --staged --no-banner --redact --log-level warn --verbose --no-color

# Prove the leak rules: every line of leaks.txt is blocked, every line of clean.txt passes
[group('checks')]
gitleaks-rules:
    @exec bash scripts/gitleaks-rules.sh

# Format the Go files in place, or only the given files
fmt *files:
    {{ golangci }} fmt {{ files }}

# Run the checks, then mark the pushed HEAD green on GitHub
[group('checks')]
signoff:
    @exec bash scripts/signoff.sh

# Sign off each layer of a stack after its checks pass, up to the first failure
[group('checks')]
[positional-arguments]
signoff-layers *branches:
    @exec bash scripts/check-layers.sh --signoff "$@"

# Merge this branch's pull request: sign off if needed, push the signed SHA to main, then update the nicely clone on every fleet machine
[positional-arguments]
merge *args:
    @exec uv run ~/.claude/skills/fleet/scripts/fleet_merge.py --method fast-forward "$@"

# Install this checkout when its commit moved, or upgrade a ncly that comes from Homebrew alone; fleet-pull runs it
fleet-apply:
    @exec bash scripts/fleet-apply.sh

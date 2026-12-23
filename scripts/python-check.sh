#!/usr/bin/env bash
set -Eeuo pipefail

# pyright resolves a sibling module only from the engine folder. Its pyrightconfig.json makes
# that folder the root of pyright, which otherwise takes the first parent with a pyproject.toml,
# such as a home folder, and checks all of it.
cd providers/transcript/python
uv tool run ruff@0.16.9 check --isolated . ../../../template/worker ../../../.agents/skills/verify-nicely/scripts/cleanup-stress.py
uv tool run ruff@0.16.9 format --isolated --check . ../../../template/worker ../../../.agents/skills/verify-nicely/scripts/cleanup-stress.py
requirements="$(mktemp)"
trap 'rm -f "${requirements}"' EXIT
uv export --quiet --no-hashes --script transcript.py >"${requirements}"
# The header pins the runtime packages; this recipe pins only the tools. pyright reads the tests, so it needs pytest.
# The nodejs extra brings its own Node.js. Without Node on PATH, the nodeenv fallback fails on the alpha versions of Node 27.
uv tool run --with-requirements "${requirements}" --with pytest==9.1.1 'pyright[nodejs]@1.1.414'
uv tool run --with-requirements "${requirements}" --with pytest-xdist==3.8.0 pytest@9.1.1 -n auto

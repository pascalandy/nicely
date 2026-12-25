package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLintUsesExistingModuleRelativeDirectories(t *testing.T) {
	root := fixture(t)
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	put(t, bin, "go", `#!/usr/bin/env bash
set -Eeuo pipefail
if [[ "${1-}" != tool ]]; then exec "${NCLY_LINT_REAL_GO}" "$@"; fi
[[ "${3-}" == golangci-lint && "${4-}" == run ]] || exit 31
shift 4
for pattern in "$@"; do
    [[ "$pattern" == ./* && -d "$pattern" ]] || exit 32
done
printf '%s\n' "$PWD" >>"${NCLY_LINT_CALLS}"
`)
	if err := os.Chmod(filepath.Join(bin, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(bin, "calls")
	t.Setenv("NCLY_LINT_REAL_GO", realGo)
	t.Setenv("NCLY_LINT_CALLS", log)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	all, err := packages(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	var p plan
	for _, pkg := range all {
		rel, err := filepath.Rel(root, pkg.dir)
		if err != nil {
			t.Fatal(err)
		}
		p.Targets = append(p.Targets, target{Module: pkg.module, Package: pkg.name, Dir: filepath.ToSlash(rel)})
	}
	if err := packagePhase(context.Background(), options{root: root}, p, "lint", "auto", ""); err != nil {
		t.Fatalf("lint received an import path or a path outside its module: %v", err)
	}
	data, err := os.ReadFile(log)
	if err != nil || len(strings.Split(strings.TrimSpace(string(data)), "\n")) != len(modules()) {
		t.Fatalf("lint did not visit all module contexts: %q, %v", data, err)
	}
}

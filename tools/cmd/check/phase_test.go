package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestCodePhaseDefersAffectedTests(t *testing.T) {
	if _, err := exec.LookPath("gitleaks"); err != nil {
		t.Skip("gitleaks is required for code-phase dispatch")
	}
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	root := fixture(t)
	put(t, root, ".gitleaks.toml", "[[rules]]\nid = 'check-probe'\nregex = 'CHECKER_SECRET_SENTINEL_[0-9]+'\n")
	put(t, root, "justfile", "[positional-arguments]\nlimits *args:\n    @echo limits executed; exit \"${NCLY_PHASE_LIMITS_EXIT:-0}\"\n")
	put(t, root, "providers/qpdf/warnings_test.go", `package qpdf
import "testing"
func TestDeferredDefect(t *testing.T) {
    if Value != 1 { t.Fatal("deferred test defect reached") }
}
`)
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "phase fixture")
	testGit(t, root, "tag", "-f", "base")
	put(t, root, "providers/qpdf/warnings.go", "package qpdf\nconst Value = 2\n")

	// Only lint tools are stubbed. Metadata, builds, tests, and security execute real programs.
	bin := t.TempDir()
	put(t, bin, "go", `#!/usr/bin/env bash
set -Eeuo pipefail
phase=""
case "${1-}" in
tool)
    if [[ "${2-}" == -n && "${3-}" == nicelyvet ]]; then
        printf '/fixture/nicelyvet\n'
        exit 0
    fi
    if [[ "${3-}" == golangci-lint ]]; then
        case "${4-}" in fmt) phase=format ;; run) phase=lint ;; esac
    fi
    ;;
build|vet) phase="${1}" ;;
esac
if [[ -n "${phase}" ]]; then
    printf '%s\n' "${phase}" >>"${NCLY_PHASE_LOG}"
    if [[ "${phase}" == "${NCLY_PHASE_FAIL-}" ]]; then exit 37; fi
    if [[ "${phase}" != build ]]; then exit 0; fi
fi
exec "${NCLY_PHASE_GO}" "$@"
`)
	if err := os.Chmod(filepath.Join(bin, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(bin, "phases")
	t.Setenv("NCLY_PHASE_GO", realGo)
	t.Setenv("NCLY_PHASE_LOG", log)
	t.Setenv("NCLY_PHASE_FAIL", "")
	t.Setenv("NCLY_PHASE_LIMITS_EXIT", "0")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, jobs := range []string{"1", "2"} {
		if err := os.WriteFile(log, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		r := invoke(t, root, "--phase", "code", "--keep-going", "--jobs", jobs)
		if r.err != nil || !strings.Contains(r.out, "limits executed") || strings.Contains(r.stderr, "phase=test ") {
			t.Fatalf("code dispatch ran tests or omitted limits: %+v", r)
		}
		for _, phase := range []string{"build", "format", "lint", "vet", "security", "limits"} {
			if !strings.Contains(r.stderr, "phase="+phase+" ") {
				t.Fatalf("code dispatch omitted %s: %+v", phase, r)
			}
		}
		data, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Fields(string(data))
		slices.Sort(got)
		if !slices.Equal(got, []string{"build", "format", "lint", "vet"}) {
			t.Fatalf("selected code tools were not executed: %v", got)
		}
	}
	for _, args := range [][]string{nil, {"--phase", "all"}, {"--phase", "test"}} {
		r := invoke(t, root, args...)
		if r.err == nil || !strings.Contains(r.out, "deferred test defect reached") {
			t.Fatalf("default, all, or test phase lost affected tests: args=%v result=%+v", args, r)
		}
	}
	for _, phase := range []string{"build", "format", "lint", "vet"} {
		t.Setenv("NCLY_PHASE_FAIL", phase)
		r := invoke(t, root, "--phase", "code")
		if r.err == nil || !strings.Contains(r.stderr, "phase="+phase+" ") || !strings.Contains(r.stderr, "exit status 37") || strings.Contains(r.out, "limits executed") {
			t.Fatalf("code failure did not stop dispatch: phase=%s result=%+v", phase, r)
		}
	}
	t.Setenv("NCLY_PHASE_FAIL", "")
	t.Setenv("NCLY_PHASE_LIMITS_EXIT", "41")
	if r := invoke(t, root, "--phase", "code"); r.err == nil || !strings.Contains(r.out, "limits executed") {
		t.Fatalf("code dispatch swallowed limits failure: %+v", r)
	}
	t.Setenv("NCLY_PHASE_LIMITS_EXIT", "0")
	put(t, root, "providers/qpdf/warnings.go", "package qpdf\nconst Value = 2\n// CHECKER_SECRET_SENTINEL_0123456789\n")
	if r := invoke(t, root, "--phase", "code"); r.err == nil || !strings.Contains(r.out+r.stderr, "leaks found") || strings.Contains(r.out, "limits executed") {
		t.Fatalf("code dispatch swallowed security failure: %+v", r)
	}
}

func TestCheckPhasesShareSelection(t *testing.T) {
	root := fixture(t)
	put(t, root, "providers/qpdf/warnings.go", "package qpdf\nconst Value = 2\n")
	put(t, root, "README.md", "valid update\n")
	want := planned(t, root)
	for _, phase := range []string{"code", "test"} {
		if got := planned(t, root, "--phase", phase); !reflect.DeepEqual(got, want) {
			t.Fatalf("phase %s changed shared selection: got %+v, want %+v", phase, got, want)
		}
	}
}

func TestCheckPhaseUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--phase", "unknown"},
		{"--phase", "code", "extra"},
		{"--phase", "code", "--jobs", "0"},
		{"--phase", "code", "--jobs", "2"},
		{"--part", "code"},
	} {
		if err := run(context.Background(), args); err == nil {
			t.Fatalf("invalid arguments accepted: %v", args)
		} else if _, ok := errors.AsType[usageError](err); !ok {
			t.Fatalf("invalid arguments lost usage error: args=%v err=%v", args, err)
		}
	}
}

func TestSelectedModulesMustBeTidy(t *testing.T) {
	stubLint(t)
	root := sharedFixture(t)
	put(t, root, "tools/cmd/read/main.go", "package main\nfunc main() {}\n")
	for _, phase := range []string{"code", "all", "test"} {
		r := invoke(t, root, "--phase", phase, "--keep-going")
		if phase == "test" {
			if r.err != nil || strings.Contains(r.stderr, "phase=tidy ") {
				t.Fatalf("test hook ran code checks: %+v", r)
			}
		} else if r.err == nil || !strings.Contains(r.out, "-require example.com/check-fixture") {
			t.Fatalf("%s missed unused module dependency: %+v", phase, r)
		}
	}
}

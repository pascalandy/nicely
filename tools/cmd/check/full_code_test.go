package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func fullCodeFixture(t *testing.T) (string, string) {
	t.Helper()
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	leaks, err := exec.LookPath("gitleaks")
	if err != nil {
		t.Skip("gitleaks is required for full code dispatch")
	}
	root := fixture(t)
	put(t, root, ".gitleaks.toml", "[[rules]]\nid = 'check-probe'\nregex = 'CHECKER_SECRET_SENTINEL_[0-9]+'\n")
	put(t, root, "providers/leaf/leaf_test.go", `package leaf
import "testing"
func TestDeferredDefect(t *testing.T) { t.Fatal("full code deferred test reached") }
`)
	put(t, root, "scripts/code-probe", `#!/usr/bin/env bash
set -Eeuo pipefail
phase="$1"
shift
printf '%s' "${phase}" >>"${NCLY_FULL_CODE_LOG}"
if (($#)); then printf ' %s' "$@" >>"${NCLY_FULL_CODE_LOG}"; fi
printf '\n' >>"${NCLY_FULL_CODE_LOG}"
if [[ "${NCLY_FULL_CODE_FAIL-}" == "${phase}" ]]; then exit 37; fi
if [[ "${NCLY_FULL_CODE_BLOCK-}" == "${phase}" ]]; then exec sleep 30; fi
if [[ "${phase}" == test ]]; then exec "${NCLY_FULL_CODE_GO}" test ./...; fi
`)
	var recipes strings.Builder
	for _, phase := range []string{"fmt-check", "lint", "tidy-check", "limits", "test"} {
		recipes.WriteString("[positional-arguments]\n" + phase + " *args:\n    @bash scripts/code-probe " + phase + " \"$@\"\n\n")
	}
	put(t, root, "justfile", recipes.String())
	put(t, root, "scripts/check.sh", "#!/usr/bin/env bash\nprintf 'unexpected exhaustive executor\\n'\nexit 29\n")
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "full code fixture")
	testGit(t, root, "tag", "-f", "base")
	put(t, root, "docs/data.json", "{}\n")
	bin := t.TempDir()
	put(t, bin, "go", `#!/usr/bin/env bash
set -Eeuo pipefail
if [[ "${1-}" != build ]]; then exec "${NCLY_FULL_CODE_GO}" "$@"; fi
[[ "${2-}" == -o && -n "${3-}" ]] || exit 32
dir="${PWD#"${NCLY_FULL_CODE_ROOT}"}"
dir="${dir#/}"
printf 'build %s' "${dir:-.}" >>"${NCLY_FULL_CODE_LOG}"
printf ' %s' "${@:4}" >>"${NCLY_FULL_CODE_LOG}"
printf '\n' >>"${NCLY_FULL_CODE_LOG}"
if [[ "${NCLY_FULL_CODE_FAIL-}" == build ]]; then exit 37; fi
exec "${NCLY_FULL_CODE_GO}" "$@"
`)
	put(t, bin, "gitleaks", `#!/usr/bin/env bash
set -Eeuo pipefail
printf 'security %s\n' "$1" >>"${NCLY_FULL_CODE_LOG}"
if [[ "${NCLY_FULL_CODE_FAIL-}" == security ]]; then exit 37; fi
exec "${NCLY_FULL_CODE_GITLEAKS}" "$@"
`)
	for _, name := range []string{"go", "gitleaks"} {
		if err := os.Chmod(filepath.Join(bin, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(bin, "calls")
	t.Setenv("NCLY_FULL_CODE_ROOT", root)
	t.Setenv("NCLY_FULL_CODE_GO", realGo)
	t.Setenv("NCLY_FULL_CODE_GITLEAKS", leaks)
	t.Setenv("NCLY_FULL_CODE_LOG", log)
	t.Setenv("NCLY_FULL_CODE_FAIL", "")
	t.Setenv("NCLY_FULL_CODE_BLOCK", "")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return root, log
}

func fullCodeCalls(t *testing.T, log string) []string {
	t.Helper()
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func TestFullCodeFallbackDefersTestsAndBuildsEveryModule(t *testing.T) {
	root, log := fullCodeFixture(t)
	r := invoke(t, root, "--phase", "code", "--keep-going", "--jobs", "3")
	if r.err != nil || strings.Contains(r.out+r.stderr, "full code deferred test reached") {
		t.Fatalf("unknown code input failed or ran tests: %+v", r)
	}
	want := []string{
		"build . ./... ./testdata/providers/...",
		"build tools ./cmd/...",
		"build testdata/providers/standalone ./...",
		"build testdata/providers/standalone-named ./...",
		"fmt-check", "lint", "tidy-check", "security dir",
		"limits --base " + testGit(t, root, "rev-parse", "base"),
	}
	if got := fullCodeCalls(t, log); !slices.Equal(got, want) {
		t.Fatalf("broad Go coverage, phase order, security, or resolved limits base lost: %v", got)
	}
	if r := invoke(t, root, "--phase", "test"); r.err == nil || !strings.Contains(r.out, "full code deferred test reached") {
		t.Fatalf("unknown test input lost the original test recipe: %+v", r)
	}
	if r := invoke(t, root); r.err == nil || !strings.Contains(r.out, "unexpected exhaustive executor") {
		t.Fatalf("default unknown input lost exhaustive dispatch: %+v", r)
	}
	put(t, root, "cmd/ncly/main.go", "package main\nfunc helper() {}\n")
	if r := invoke(t, root, "--phase", "code"); r.err == nil || !strings.Contains(r.out+r.stderr, "function main is undeclared") {
		t.Fatalf("code fallback did not link executable packages: %+v", r)
	}
}

func TestFullCodeFallbackFailures(t *testing.T) {
	root, log := fullCodeFixture(t)
	for _, phase := range []string{"build", "fmt-check", "lint", "tidy-check", "security", "limits"} {
		for _, keep := range []bool{false, true} {
			if err := os.WriteFile(log, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("NCLY_FULL_CODE_FAIL", phase)
			args := []string{"--phase", "code"}
			if keep {
				args = append(args, "--keep-going")
			}
			r := invoke(t, root, args...)
			if r.err == nil || !strings.Contains(r.stderr, "phase="+phase+" ") || !strings.Contains(r.stderr, "exit status 37") {
				t.Fatalf("failure was swallowed: phase=%s keep=%t result=%+v", phase, keep, r)
			}
			calls := fullCodeCalls(t, log)
			last := calls[len(calls)-1]
			if keep {
				if !strings.HasPrefix(last, "limits --base ") {
					t.Fatalf("keep-going stopped early after %s: %v", phase, calls)
				}
			} else if strings.Fields(last)[0] != phase {
				t.Fatalf("fail-fast continued after %s: %v", phase, calls)
			}
		}
	}
}

func TestFullCodeFallbackScansWorkspaceAndCommittedRange(t *testing.T) {
	for _, state := range []string{"workspace", "removed from head"} {
		t.Run(state, func(t *testing.T) {
			root, log := fullCodeFixture(t)
			put(t, root, "docs/data.json", "CHECKER_SECRET_SENTINEL_0123456789\n")
			if state == "removed from head" {
				testGit(t, root, "add", ".")
				testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "marker")
				put(t, root, "docs/data.json", "{}\n")
				testGit(t, root, "add", ".")
				testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "clean")
			}
			r := invoke(t, root, "--phase", "code")
			calls := fullCodeCalls(t, log)
			if r.err == nil || !strings.Contains(r.out+r.stderr, "leaks found") || !strings.HasPrefix(calls[len(calls)-1], "security ") {
				t.Fatalf("full code dispatch lost %s scan or continued after failure: %+v calls=%v", state, r, calls)
			}
		})
	}
}

func TestFullCodeFallbackCancellation(t *testing.T) {
	root, log := fullCodeFixture(t)
	t.Setenv("NCLY_FULL_CODE_FAIL", "fmt-check")
	t.Setenv("NCLY_FULL_CODE_BLOCK", "lint")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{"--root", root, "--phase", "code", "--keep-going"})
	}()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(20 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case err := <-done:
			t.Fatalf("dispatch ended before cancellation: %v", err)
		case <-deadline.C:
			t.Fatal("code fallback did not reach blocking lint recipe")
		case <-ticker.C:
			data, _ := os.ReadFile(log)
			if !strings.Contains(string(data), "\nlint\n") {
				continue
			}
			cancel()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("cancellation was swallowed: %v", err)
				}
				if exited, ok := errors.AsType[*exec.ExitError](err); !ok || exited.ExitCode() != 37 {
					t.Fatalf("cancellation lost the earlier code failure: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("code fallback did not stop its child after cancellation")
			}
			if calls := fullCodeCalls(t, log); calls[len(calls)-1] != "lint" {
				t.Fatalf("keep-going continued after cancellation: %v", calls)
			}
			return
		}
	}
}

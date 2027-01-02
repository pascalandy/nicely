package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestChangedContentSecurity(t *testing.T) {
	if _, err := exec.LookPath("gitleaks"); err != nil {
		t.Skip("gitleaks is required for the changed-content security integration")
	}
	justfile, err := os.ReadFile("../../../justfile")
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"staged with clean workspace", "untracked", "removed in a later commit"} {
		t.Run(state, func(t *testing.T) {
			root := fixture(t)
			put(t, root, ".gitleaks.toml", "[[rules]]\nid = 'check-probe'\nregex = 'CHECKER_SECRET_SENTINEL_[0-9]+'\n")
			put(t, root, "justfile", string(justfile))
			// A synthetic marker proves redaction without storing a credential.
			secret := "CHECKER_SECRET_SENTINEL_0123456789"
			put(t, root, "changed content.txt", secret+"\n")
			switch state {
			case "staged with clean workspace":
				testGit(t, root, "add", "changed content.txt")
				put(t, root, "changed content.txt", "clean workspace\n")
			case "removed in a later commit":
				testGit(t, root, "add", "changed content.txt")
				testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "marker")
				put(t, root, "changed content.txt", "clean workspace\n")
				testGit(t, root, "add", "changed content.txt")
				testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "clean")
			}
			var r checkResult
			if state == "staged with clean workspace" {
				cmd := exec.CommandContext(t.Context(), "just", "gitleaks-staged")
				cmd.Dir, cmd.Env = root, cleanEnv()
				data, err := cmd.CombinedOutput()
				r = checkResult{stderr: string(data), err: err}
			} else {
				t.Setenv("NCLY_CHECK_SECURITY_PROBE", "1")
				r = invoke(t, root)
			}
			if r.err == nil {
				t.Fatalf("%s secret escaped scanning", state)
			}
			if strings.Contains(r.out+r.stderr, secret) {
				t.Fatal("scanner output disclosed the marker")
			}
			if !strings.Contains(r.out+r.stderr, "leaks found") {
				t.Fatalf("failed before detecting the marker: %+v", r)
			}
		})
	}
}

func TestFullDispatchIncludesExplicitAndConservativeTiers(t *testing.T) {
	if _, err := exec.LookPath("gitleaks"); err != nil {
		t.Skip("gitleaks is required for full dispatch")
	}
	for _, mode := range []string{"explicit with docs", "unknown docs input", "code with explicit full", "test with explicit full", "security failure with keep-going"} {
		t.Run(mode, func(t *testing.T) {
			root := fixture(t)
			put(t, root, ".gitleaks.toml", "[[rules]]\nid = 'check-probe'\nregex = 'CHECKER_SECRET_SENTINEL_[0-9]+'\n")
			put(t, root, "justfile", "gitleaks-staged:\n    gitleaks git --staged --no-banner --redact --log-level warn\n")
			put(t, root, "scripts/check.sh", `#!/usr/bin/env bash
[[ "${1-}" == --base && "${2-}" == "$(git rev-parse base)" ]] || exit 19
printf 'exhaustive executor reached\n'
exit 23
`)
			testGit(t, root, "add", ".")
			testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "executor fixture")
			testGit(t, root, "tag", "-f", "base")
			args := []string{"--full"}
			if mode == "explicit with docs" {
				put(t, root, "docs/change.md", "changed\n")
				put(t, root, "providers/qpdf/warnings.go", "package qpdf\nconst Value = 2\n")
			}
			if mode == "unknown docs input" {
				put(t, root, "docs/data.json", "{}\n")
				args = nil
			}
			if mode == "code with explicit full" {
				args = append(args, "--phase", "code")
			}
			if mode == "test with explicit full" {
				args = append(args, "--phase", "test")
			}
			if mode == "security failure with keep-going" {
				put(t, root, "changed.txt", "CHECKER_SECRET_SENTINEL_0123456789\n")
				args = append(args, "--keep-going")
			}
			r := invoke(t, root, args...)
			if r.err == nil || !strings.Contains(r.out, "exhaustive executor reached") || !strings.Contains(r.stderr, "exit status 23") {
				t.Fatalf("full executor or its failure was skipped: %+v", r)
			}
		})
	}
}

func TestGitleaksScansOnlyHistoryReachableFromHEAD(t *testing.T) {
	if _, err := exec.LookPath("gitleaks"); err != nil {
		t.Skip("gitleaks is required for the history scan")
	}
	root := fixture(t)
	for _, name := range []string{"justfile", ".gitleaks.toml"} {
		data, err := os.ReadFile("../../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		put(t, root, name, string(data))
	}
	testGit(t, root, "config", "user.name", "Fixture")
	testGit(t, root, "config", "user.email", "test@example.com")
	put(t, root, "README.md", "/home/"+"fixture-user\n")
	testGit(t, root, "commit", "-qam", "add marker")
	put(t, root, "README.md", "valid\n")
	testGit(t, root, "commit", "-qam", "remove marker")

	scan := func() ([]byte, error) {
		cmd := exec.CommandContext(t.Context(), "just", "gitleaks")
		cmd.Dir, cmd.Env = root, cleanEnv()
		return cmd.CombinedOutput()
	}
	testGit(t, root, "switch", "--detach", "base")
	if out, err := scan(); err != nil {
		t.Fatalf("unrelated branch failed scan: %v: %s", err, out)
	}
	testGit(t, root, "switch", "-")
	if out, err := scan(); err == nil || !strings.Contains(string(out), "leaks found") {
		t.Fatalf("expected a leak in an ancestor: %v: %s", err, out)
	}
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The subprocess exercises the command's real flags, Git boundary, go list, and execution.
func TestCheckProcess(t *testing.T) {
	if os.Getenv("NCLY_CHECK_HELPER") != "1" {
		return
	}
	i := slices.Index(os.Args, "--")
	if i < 0 {
		os.Exit(2)
	}
	if os.Getenv("NCLY_CHECK_SECURITY_PROBE") == "1" {
		root := os.Args[i+2]
		c, err := discover(context.Background(), root, "base", "")
		if err == nil {
			err = security(context.Background(), root, plan{Base: c.Base, Head: c.Head, Paths: c.Paths})
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	if err := run(context.Background(), os.Args[i+1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func fixture(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "no-global"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("NCLY_TEST_TARGET", "")
	t.Setenv("NCLY_CHECK_BASE", "base")
	files := map[string]string{
		"go.mod":                               "module example.com/check-fixture\n\ngo 1.27.0\n",
		"root.go":                              "package fixture\nconst Value = 1\n",
		"README.md":                            "valid\n",
		"cmd/ncly/main.go":                     "package main\nfunc main() {}\n",
		"internal/cli/cli.go":                  "package cli\nconst Value = 1\n",
		"sdk/contract/contract.go":             "package contract\nconst Value = 1\n",
		"sdk/providertest/kit.go":              "package providertest\nconst Value = 1\n",
		"providers/skill/skill.go":             "package skill\nconst Value = 1\n",
		"providers/qpdf/warnings.go":           "package qpdf\nconst Value = 1\n",
		"providers/qpdf/cmd/ncly-qpdf/main.go": "package main\nimport \"example.com/check-fixture/providers/qpdf\"\nfunc main() { _ = qpdf.Value }\n",
		"providers/leaf/leaf.go":               "package leaf\nconst Value = 1\n",
		"providers/leaf/spare.go":              "package leaf\nconst Spare = 2\n",
		"providers/other/other.go":             "package other\nconst Value = 3\n",
		"testdata/providers/sample/sample.go":  "package sample\nconst Value = 4\n",
		"tools/go.mod":                         "module example.com/check-tools\n\ngo 1.27.0\n\nrequire example.com/check-fixture v0.0.0\n\nreplace example.com/check-fixture => ..\n",
		"tools/cmd/read/main.go":               "package main\nimport _ \"example.com/check-fixture\"\nfunc main() {}\n",
		"tools/cmd/distill/main.go":            "package main\nfunc main() {}\n",
		"tools/cmd/plan/main.go":               "package main\nfunc main() {}\n",
		"tools/cmd/toolgraph/main.go":          "package main\nfunc main() {}\n",
		"scripts/test.sh":                      "[[ \"$*\" == 'packages race' ]] && go list ./sdk/... ./internal/...\n",
	}
	for _, name := range []string{"standalone", "standalone-named"} {
		base := "testdata/providers/" + name + "/"
		files[base+"go.mod"] = "module example.com/" + name + "\n\ngo 1.27.0\n\nrequire example.com/check-fixture v0.0.0\n\nreplace example.com/check-fixture => ../../..\n"
		files[base+"fixture.go"] = "package standalone\nimport _ \"example.com/check-fixture\"\nconst Value = 1\n"
	}
	for name, data := range files {
		put(t, root, name, data)
	}
	testGit(t, root, "init", "-q")
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Check fixture", "-c", "user.email=test@example.com", "commit", "-qm", "fixture")
	testGit(t, root, "tag", "base")
	return root
}

func put(t *testing.T, root, name, data string) {
	t.Helper()
	file := repositoryPath(root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func testGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = root, cleanEnv()
	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, data)
	}
	return strings.TrimSpace(string(data))
}

type checkResult struct {
	out, stderr string
	err         error
}

func invoke(t *testing.T, root string, args ...string) checkResult {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	words := []string{"-test.run=^TestCheckProcess$", "--", "--root", root}
	cmd := exec.CommandContext(t.Context(), executable, append(words, args...)...)
	// Under -race, a process sleeps for one second before it exits, unless GORACE says otherwise.
	cmd.Env = append(cleanEnv(), "NCLY_CHECK_HELPER=1", "GORACE=atexit_sleep_ms=0")
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err = cmd.Run()
	return checkResult{out.String(), stderr.String(), err}
}

func planned(t *testing.T, root string, args ...string) plan {
	t.Helper()
	r := invoke(t, root, append([]string{"--plan"}, args...)...)
	if r.err != nil {
		t.Fatalf("check plan: %v\n%s", r.err, r.stderr)
	}
	var p plan
	if err := json.Unmarshal([]byte(r.out), &p); err != nil {
		t.Fatalf("plan JSON: %v: %s", err, r.out)
	}
	return p
}

func selected(p plan, name string) bool {
	return slices.ContainsFunc(p.Targets, func(target target) bool { return target.Package == name })
}

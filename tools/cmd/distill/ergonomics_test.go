package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/live"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"
)

func TestHelpFlagsExitZero(t *testing.T) {
	for _, args := range [][]string{
		{"--help"},
		{"-h"},
		{"help"},
		{"start", "--help"},
		{"status", "--help"},
		{"verify", "--help"},
	} {
		var out, errBuf bytes.Buffer
		if code := run(args, &out, &errBuf); code != 0 {
			t.Fatalf("run(%v) exit = %d, want 0 (stderr=%s)", args, code, errBuf.String())
		}
		if !strings.Contains(out.String(), "usage: just distill start") {
			t.Fatalf("run(%v) stdout = %q, want usage", args, out.String())
		}
	}
}

func TestFormatDiagnosticsIncludesExampleHint(t *testing.T) {
	err := formatDiagnostics("scope", []records.Diagnostic{
		{File: "inventory.toml", Field: "sources[0].items", Message: "duplicate id"},
		{File: "inventory.toml", Field: "coverage[1].flags", Job: "decompress", Message: "duplicate flags"},
	})
	got := err.Error()
	for _, want := range []string{
		"scope (2 issues):",
		"inventory.toml sources[0].items: duplicate id",
		"inventory.toml coverage[1].flags [decompress]: duplicate flags",
		"providers/gzip/inventory.toml",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("formatted diagnostic missing %q:\n%s", want, got)
		}
	}
}

func TestDefaultLivePlanResolvesHeadAndProgram(t *testing.T) {
	repo := testutil.TempDir(t)
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "init")
	head := runGit("rev-parse", "HEAD")

	binDir := testutil.TempDir(t)
	fakeBin := filepath.Join(binDir, "demo-tool")
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	fakeSh := filepath.Join(binDir, "sh")
	if err := os.WriteFile(fakeSh, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	plan, err := defaultLivePlan(live.Binding{
		Repository: repo,
		Tool:       "demo",
		Executable: "demo-tool",
		Programs:   map[string]string{"sh": "1"},
	})
	if err != nil {
		t.Fatalf("defaultLivePlan: %v", err)
	}
	if plan.Build.Revision != head || plan.Build.Package != "./providers/demo/cmd/ncly-demo" || plan.Build.Name != "ncly-demo" || plan.Program != fakeBin || len(plan.Programs) != 1 || !filepath.IsAbs(plan.Programs["sh"]) || plan.Programs["sh"] == fakeSh {
		t.Fatalf("unexpected default plan: %+v", plan)
	}
	if _, err := defaultLivePlan(live.Binding{Repository: repo, Tool: "demo", Executable: "demo-tool", Programs: map[string]string{"absent-program": "1"}}); err == nil {
		t.Fatal("accepted a second program that is absent")
	}
}

func TestStartMissingSelectionGivesHint(t *testing.T) {
	repo := testutil.TempDir(t)
	if err := os.MkdirAll(filepath.Join(repo, "docs", "tool-graph"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "providers"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "docs", "tool-graph", "graph.toml"), []byte("[tool.demo]\nkind = \"cli\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	inputDir := testutil.TempDir(t)
	ws := filepath.Join(testutil.TempDir(t), "attempt-1")
	_, err := InitAttempt(repo, "demo", InitOptions{Mode: "new", Workspace: ws, Input: inputDir})
	if err == nil || !strings.Contains(err.Error(), "missing selection.toml") || !strings.Contains(err.Error(), "providers/gzip/selection.toml") {
		t.Fatalf("InitAttempt error = %v, want missing selection.toml hint", err)
	}
}

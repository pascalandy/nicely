package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// scripts/test-parts-test.sh guards the parts of just test, and runs in the part shell itself. So this
// test, in another part, proves that no list drops the shell part or that guard.
func TestNoListDropsTheScriptTests(t *testing.T) {
	for _, tc := range []struct{ file, line string }{
		{"check.sh", `(?m)^checks=\(.* test-shell .*\)$`},
		{"test.sh", `(?m)^parts=\((.* )?shell( .*)?\)$`},
		{"test.sh", `(?m)^fct_shell\(\) \{\n(\t.*\n)*?\tfor name in test-parts `},
	} {
		data, err := os.ReadFile("../../../scripts/" + tc.file)
		if err != nil {
			t.Fatal(err)
		}
		if !regexp.MustCompile(tc.line).Match(data) {
			t.Errorf("scripts/%s no longer runs the script tests: no line matches %s", tc.file, tc.line)
		}
	}
}

func checkTierCoverage(t *testing.T, affected string) {
	t.Helper()
	bin := t.TempDir()
	put(t, bin, "just", "#!/bin/sh\nshift 4\necho \"$@\"\n")
	if err := os.Chmod(filepath.Join(bin, "just"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "../../../scripts/check.sh")
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		t.Fatalf("list full checks: %q, %v", out, err)
	}
	for line := range strings.Lines(string(out)) {
		check, _, _ := strings.Cut(strings.TrimSpace(line), " --")
		var phase string
		switch check {
		case "fmt-check":
			phase = "format"
		case "lint", "limits", "test-shell":
			phase = check
		case "vet-other":
			phase = "vet"
		case "tidy-check":
			phase = "tidy"
		case "test-go", "race", "test-kit", "test-tools":
			phase = "test"
		case "template named", "template whole", "template upgrade":
			phase = "template"
		case "gitleaks":
			phase = "security"
		case "python", "release-lint", "gitleaks-rules":
			continue
		default:
			t.Fatalf("classify new full check %q for the affected tier", check)
		}
		if !strings.Contains(affected, "phase="+phase+" ") {
			t.Errorf("full check %s lost affected phase %s", check, phase)
		}
	}
}

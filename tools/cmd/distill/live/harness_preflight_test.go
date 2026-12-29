package live

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHarnessPreflightRejectsTextJSONAssertions(t *testing.T) {
	for _, tc := range []struct {
		name     string
		expected Outcome
		equal    map[string]json.RawMessage
	}{
		{"fields", Outcome{Fields: map[string]any{"pages": float64(1)}}, nil},
		{"Equal", Outcome{Files: map[string]File{"out.txt": {Exists: false}}}, map[string]json.RawMessage{"pages": json.RawMessage("1")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := Assertion{Job: "text", ID: tc.name, Args: []string{"text", "--json"}, Expected: tc.expected, Equal: tc.equal}
			raw, err := runHarnessManifest(t, testSchemaManifest, "#!/bin/sh\nprintf 'plain text\\n'\n", a)
			if err == nil || !bytesContains(raw, "a text command cannot expect JSON fields or equal checks") {
				t.Fatalf("text JSON assertion was not rejected: %s", raw)
			}
		})
	}
}

func TestHarnessPreflightRejectsDryRunReportExit78(t *testing.T) {
	manifest := strings.Replace(testSchemaManifest,
		"path = \"demo report\"\nsummary = \"demo.report\"\neffects = { user_writes = false, network = false, paid = false }\nrequires = { bins = [\"demo\"] }",
		"path = \"demo report\"\nsummary = \"demo.report\"\neffects = { user_writes = false, network = false, paid = false }\nrequires = { bins = [\"demo\"] }\nmodes = { dry_run = true }", 1)
	if manifest == testSchemaManifest {
		t.Fatal("report manifest fixture did not gain dry-run mode")
	}
	a := Assertion{Job: "report", ID: "dry-78", Args: []string{"report", "--dry-run", "--json"}, Expected: Outcome{Exit: 78}}
	raw, err := runHarnessManifest(t, manifest, "#!/bin/sh\necho '{\"ok\":false,\"contract_version\":1,\"findings\":[\"issue\"]}'\nexit 78\n", a)
	if err == nil || !bytesContains(raw, "a non-zero exit without code requires a report command expecting exit 78") {
		t.Fatalf("dry-run report exit 78 was not rejected: %s", raw)
	}
}

func runHarnessManifest(t *testing.T, manifest, script string, assertion Assertion) ([]byte, error) {
	t.Helper()
	goPath, err := exec.LookPath("go")
	must(t, err)
	repo, err := filepath.Abs("../../../..")
	must(t, err)
	dir := t.TempDir()
	provider := filepath.Join(dir, "ncly-demo")
	put(t, provider, script)
	must(t, os.Chmod(provider, 0o700))
	put(t, provider+".toml", manifest)
	target := filepath.Join(dir, "target")
	must(t, os.MkdirAll(filepath.Join(target, "fixtures"), 0o700))
	input, err := json.Marshal(harnessInput{Timeout: 30 * time.Second, Tool: "demo", Executable: provider, Target: target, Cases: []Case{{ID: "case", Assertions: []Assertion{assertion}}}})
	must(t, err)
	put(t, filepath.Join(dir, "input.json"), string(input))
	put(t, filepath.Join(dir, "harness_test.go"), harness)
	cmd := exec.CommandContext(t.Context(), goPath, "test", "-json", "-count=1", filepath.Join(dir, "harness_test.go"))
	cmd.Dir = repo
	raw, runErr := cmd.Output()
	return raw, runErr
}

func bytesContains(raw []byte, want string) bool { return strings.Contains(string(raw), want) }

package live

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testSchemaManifest = `format_version = 1
contract_version = 1
domain = "demo"

[programs.demo]
version = "1.0.0"

[[errors]]
code = "DEMO_BAD"
exit = 2

[[commands]]
path = "demo"
summary = "demo.summary"

[[commands]]
path = "demo inspect"
summary = "demo.inspect"
effects = { user_writes = false, network = false, paid = false }
requires = { bins = ["demo"] }

[commands.result.schema]
type = "object"
required = ["pages"]
properties = { pages = { type = "integer", minimum = 0 }, token = { type = "string", pattern = "^[a-z0-9-]+$" }, meta = { type = "object" }, tags = { type = "object", additionalProperties = { type = "integer" } }, items = { type = "array" }, big = { type = "integer" } }

[[commands]]
path = "demo write"
summary = "demo.write"
effects = { user_writes = true, network = false, paid = false }
requires = { bins = ["demo"] }
modes = { dry_run = true }
args = [
  { name = "output", required = true, summary = "demo.arg.output" },
]
flags = [
  { name = "label", shorthand = "l", summary = "demo.flag.label", value = "text" },
]

[commands.result.schema]
type = "object"
required = ["output"]
properties = { output = { type = "string", minLength = 1 } }

[commands.result.dry_run_schema]
type = "object"
required = ["dry_run", "planned"]
properties = { dry_run = { const = true }, planned = { type = "boolean" } }

[[commands]]
path = "demo report"
summary = "demo.report"
effects = { user_writes = false, network = false, paid = false }
requires = { bins = ["demo"] }

[commands.result]
kind = "report"

[commands.result.schema]
type = "object"
required = ["findings"]
properties = { findings = { type = "array", items = { type = "string" } } }

[[commands]]
path = "demo text"
summary = "demo.text"
effects = { user_writes = false, network = false, paid = false }
requires = { bins = ["demo"] }
modes = { dry_run = true }

[commands.result]
kind = "text"
`

func runDemoHarness(t *testing.T, script string, a Assertion) ([]byte, error, map[string][]observation, error) {
	t.Helper()
	return runDemoHarnessWithTimeout(t, script, a, 30*time.Second)
}

func runDemoHarnessWithTimeout(t *testing.T, script string, a Assertion, timeout time.Duration) ([]byte, error, map[string][]observation, error) {
	t.Helper()
	goPath, err := exec.LookPath("go")
	must(t, err)
	repo, err := filepath.Abs("../../../..")
	must(t, err)
	dir := t.TempDir()
	provider := filepath.Join(dir, "ncly-demo")
	put(t, provider, script)
	must(t, os.Chmod(provider, 0o700))
	put(t, provider+".toml", testSchemaManifest)
	in := harnessInput{
		Timeout:    timeout,
		Tool:       "demo",
		Executable: provider,
		Target:     dir,
		Cases:      []Case{{ID: "case", Assertions: []Assertion{a}}},
	}
	rawIn, err := json.Marshal(in)
	must(t, err)
	put(t, filepath.Join(dir, "input.json"), string(rawIn))
	put(t, filepath.Join(dir, "harness_test.go"), harness)
	cmd := exec.CommandContext(t.Context(), goPath, "test", "-json", "-count=1", filepath.Join(dir, "harness_test.go"))
	cmd.Dir = repo
	raw, runErr := cmd.Output()
	obs, evErr := readEvents(bytes.NewReader(raw))
	return raw, runErr, obs, evErr
}

func TestHarnessAnswerSchema(t *testing.T) {
	const okDry = `#!/bin/sh
echo '{"ok":true,"contract_version":1,"dry_run":true,"planned":true}'
`
	const okWrite = `#!/bin/sh
printf 'hello' > out.pdf
echo '{"ok":true,"contract_version":1,"output":"out.pdf"}'
`
	tests := []struct {
		name    string
		script  string
		a       Assertion
		wantErr string
	}{
		{
			name:    "missing-required",
			script:  "#!/bin/sh\necho '{\"ok\":true,\"contract_version\":1,\"Pages\":2}'\n",
			a:       Assertion{Job: "inspect", ID: "missing-req", Args: []string{"inspect", "--json"}, Expected: Outcome{Fields: map[string]any{"pages": float64(2)}}},
			wantErr: "inspect/missing-req [answer_schema]:",
		},
		{
			name:    "wrong-type",
			script:  "#!/bin/sh\necho '{\"ok\":true,\"contract_version\":1,\"pages\":\"two\"}'\n",
			a:       Assertion{Job: "inspect", ID: "wrong-type", Args: []string{"inspect", "--json"}, Expected: Outcome{Fields: map[string]any{"pages": float64(2)}}},
			wantErr: "inspect/wrong-type [answer_schema]:",
		},
		{
			name:   "dry-run-long-pass",
			script: okDry,
			a:      Assertion{Job: "write", ID: "dry-long", Args: []string{"write", "out.pdf", "--dry-run", "--json"}, Expected: Outcome{Files: map[string]File{"out.pdf": {Exists: false}}}},
		},
		{
			name:    "dry-run-long-fail",
			script:  "#!/bin/sh\necho '{\"ok\":true,\"contract_version\":1,\"output\":\"out.pdf\"}'\n",
			a:       Assertion{Job: "write", ID: "dry-fail", Args: []string{"write", "out.pdf", "--dry-run", "--json"}, Expected: Outcome{Files: map[string]File{"out.pdf": {Exists: false}}}},
			wantErr: "write/dry-fail [answer_schema]:",
		},
		{
			name:   "dry-run-equals-true",
			script: okDry,
			a:      Assertion{Job: "write", ID: "dry-eq-true", Args: []string{"write", "out.pdf", "--dry-run=true", "--json"}, Expected: Outcome{Files: map[string]File{"out.pdf": {Exists: false}}}},
		},
		{
			name:   "dry-run-equals-false",
			script: okWrite,
			a:      Assertion{Job: "write", ID: "dry-eq-false", Args: []string{"write", "out.pdf", "--dry-run", "--dry-run=false", "--json"}, Expected: Outcome{Files: map[string]File{"out.pdf": {Exists: true}}}},
		},
		{
			name:   "dry-run-short",
			script: okDry,
			a:      Assertion{Job: "write", ID: "dry-short", Args: []string{"write", "out.pdf", "-n", "--json"}, Expected: Outcome{Files: map[string]File{"out.pdf": {Exists: false}}}},
		},
		{
			name:   "value-flag-consumes-dry-run",
			script: okWrite,
			a:      Assertion{Job: "write", ID: "val-flag", Args: []string{"write", "out.pdf", "--label", "--dry-run", "-l", "-n", "--json"}, Expected: Outcome{Files: map[string]File{"out.pdf": {Exists: true}}}},
		},
		{
			name:   "terminator-stops-dry-run",
			script: okWrite,
			a:      Assertion{Job: "write", ID: "term-flag", Args: []string{"write", "out.pdf", "--json", "--", "--dry-run"}, Expected: Outcome{Files: map[string]File{"out.pdf": {Exists: true}}}},
		},
		{
			name:   "report-pass",
			script: "#!/bin/sh\necho '{\"ok\":true,\"contract_version\":1,\"findings\":[\"ok\"],\"count\":1}'\n",
			a:      Assertion{Job: "rep", ID: "ok", Args: []string{"report", "--json"}, Expected: Outcome{Fields: map[string]any{"count": float64(1)}}},
		},
		{
			name:   "report-exit-78-pass",
			script: "#!/bin/sh\necho '{\"ok\":false,\"contract_version\":1,\"findings\":[\"issue-1\"],\"count\":1}'\nexit 78\n",
			a: Assertion{
				Job:      "rep",
				ID:       "human",
				Args:     []string{"report", "--json"},
				Expected: Outcome{Exit: 78, Fields: map[string]any{"count": float64(1)}},
				Equal:    map[string]json.RawMessage{"findings": json.RawMessage(`["issue-1"]`)},
			},
		},
		{
			name:    "report-exit-78-missing-required",
			script:  "#!/bin/sh\necho '{\"ok\":false,\"contract_version\":1,\"count\":1}'\nexit 78\n",
			a:       Assertion{Job: "rep", ID: "bad", Args: []string{"report", "--json"}, Expected: Outcome{Exit: 78, Fields: map[string]any{"count": float64(1)}}},
			wantErr: "rep/bad [answer_schema]:",
		},
		{
			name:    "non-report-exit-78-no-code",
			script:  "#!/bin/sh\necho '{\"ok\":true,\"contract_version\":1,\"pages\":1}'\n",
			a:       Assertion{Job: "inspect", ID: "bad-78", Args: []string{"inspect", "--json"}, Expected: Outcome{Exit: 78, Fields: map[string]any{"pages": float64(1)}}},
			wantErr: "inspect/bad-78 [preflight]:",
		},
		{
			name:   "refusal-preserved",
			script: "#!/bin/sh\necho '{\"ok\":false,\"contract_version\":1,\"errors\":[{\"code\":\"DEMO_BAD\",\"message\":\"bad\",\"hint\":\"fix\"}]}' >&2\nexit 2\n",
			a:      Assertion{Job: "inspect", ID: "refuse", Args: []string{"inspect", "--json"}, Expected: Outcome{Exit: 2, Code: "DEMO_BAD"}},
		},
		{
			name:   "text-plain-pass",
			script: "#!/bin/sh\nprintf 'hello world\\nsecond line\\n'\nprintf 'saved' > out.txt\n",
			a:      Assertion{Job: "txt", ID: "ok", Args: []string{"text", "--json"}, Expected: Outcome{Files: map[string]File{"out.txt": {Exists: true, SHA256: hash([]byte("saved"))}}}},
		},
		{
			name:    "text-rejects-fields",
			script:  "#!/bin/sh\nprintf 'hello world\\n'\n",
			a:       Assertion{Job: "txt", ID: "bad-fields", Args: []string{"text", "--json"}, Expected: Outcome{Fields: map[string]any{"lines": float64(3)}}},
			wantErr: "txt/bad-fields [preflight]:",
		},
		{
			name:    "text-rejects-equal",
			script:  "#!/bin/sh\nprintf 'hello world\\n'\n",
			a:       Assertion{Job: "txt", ID: "bad-equal", Args: []string{"text", "--json"}, Equal: map[string]json.RawMessage{"lines": json.RawMessage(`3`)}},
			wantErr: "txt/bad-equal [preflight]:",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			raw, runErr, obs, evErr := runDemoHarness(t, tc.script, tc.a)
			if tc.wantErr != "" {
				if runErr == nil || evErr == nil || !strings.Contains(evErr.Error(), tc.wantErr) || !strings.Contains(evErr.Error(), "TestDistill/case") {
					t.Fatalf("want error containing %q, got runErr=%v evErr=%v raw=%s", tc.wantErr, runErr, evErr, raw)
				}
				return
			}
			if runErr != nil || evErr != nil {
				t.Fatalf("unexpected failure: runErr=%v evErr=%v raw=%s", runErr, evErr, raw)
			}
			wantDigest, err := equalDigest(tc.a.Equal)
			must(t, err)
			if cause := mismatchCause(tc.a, obs["TestDistill/case"][0], wantDigest); cause != "" {
				t.Fatalf("unexpected mismatch cause: %s", cause)
			}
		})
	}
}

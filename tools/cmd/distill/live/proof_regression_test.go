package live

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func TestS1SecretNoLeakOnPatternAndEqual(t *testing.T) {
	const secret = "SECRET_LEAK_TOKEN_999"

	t.Run("pattern-schema-sanitized", func(t *testing.T) {
		script := "#!/bin/sh\necho '{\"ok\":true,\"contract_version\":1,\"pages\":2,\"token\":\"" + secret + "\"}'\n"
		a := Assertion{
			Job:      "inspect",
			ID:       "secret-pat",
			Args:     []string{"inspect", "--json"},
			Expected: Outcome{Fields: map[string]any{"pages": float64(2)}},
		}
		raw, runErr, _, evErr := runDemoHarness(t, script, a)
		if runErr == nil || evErr == nil {
			t.Fatalf("expected pattern failure, got runErr=%v evErr=%v", runErr, evErr)
		}
		if !strings.Contains(evErr.Error(), "inspect/secret-pat [answer_schema]:") || !strings.Contains(evErr.Error(), "/token") || !strings.Contains(evErr.Error(), "pattern") {
			t.Fatalf("missing structural metadata in %q", evErr.Error())
		}
		if strings.Contains(string(raw), secret) || strings.Contains(evErr.Error(), secret) {
			t.Fatalf("secret leaked in pattern failure: raw=%s err=%v", raw, evErr)
		}
	})

	t.Run("equal-mismatch-receipt-sanitized", func(t *testing.T) {
		script := "#!/bin/sh\necho '{\"ok\":true,\"contract_version\":1,\"pages\":2,\"meta\":{\"token\":\"" + secret + "\"}}'\n"
		a := Assertion{
			Job:   "inspect",
			ID:    "secret-eq",
			Args:  []string{"inspect", "--json"},
			Equal: map[string]json.RawMessage{"meta": json.RawMessage(`{"token":"` + secret + `-want"}`)},
		}
		raw, runErr, obs, evErr := runDemoHarness(t, script, a)
		must(t, runErr)
		must(t, evErr)
		if strings.Contains(string(raw), secret) {
			t.Fatalf("secret leaked into harness stream: %s", raw)
		}
		got := obs["TestDistill/case"][0]
		if got.EqualMatched {
			t.Fatal("expected Equal mismatch")
		}

		w, err := workspace.Create(testutil.TempDir(t), "first")
		must(t, err)
		goPath, err := exec.LookPath("go")
		must(t, err)
		src := filepath.Join(w.Dir(), "source")
		put(t, filepath.Join(src, "go.mod"), "module example.com/fixture\n\ngo 1.27.0\n")
		put(t, filepath.Join(src, "main.go"), "package main\nfunc main(){}\n")
		build := workspace.Build{
			Go: goPath, Source: src, Package: "./main.go", Name: "ncly-demo",
			Revision: strings.Repeat("b", 40),
			Sidecars: map[string][]byte{"ncly-demo.toml": []byte("fixture")},
		}
		must(t, w.Build(t.Context(), build))
		verified, err := w.Verified()
		must(t, err)

		b := Binding{
			Attempt: "first", Tool: "demo", Version: "1", Executable: "demo",
			SelectionSHA256: strings.Repeat("a", 64),
			Required:        map[string][]string{"inspect": {"secret-eq"}},
			Coverage:        []inventory.Coverage{approved("inspect", "secret-eq", "inspect")},
		}
		p := Plan{Cases: []Case{{ID: "case", Assertions: []Assertion{a}}}}
		report := compare(b, p, verified, nil, hash([]byte("tool")), obs)
		report.Clean = true
		report.Receipts[0].Clean = true
		must(t, saveReport(w, &report))

		if summary := formatMissing(report); strings.Contains(summary, secret) {
			t.Fatalf("secret leaked into missing summary: %s", summary)
		}
		rawAudit, err := os.ReadFile(filepath.Join(w.Dir(), report.Receipts[0].Audit))
		must(t, err)
		if bytes.Contains(rawAudit, []byte(secret)) {
			t.Fatalf("secret leaked into saved receipt: %s", rawAudit)
		}
	})
}

func TestS2ReportExit78Validation(t *testing.T) {
	validReport := Assertion{
		Job:      "rep",
		ID:       "human",
		Args:     []string{"report", "--json"},
		Expected: Outcome{Exit: 78, Fields: map[string]any{"count": float64(1)}},
		Equal:    map[string]json.RawMessage{"findings": json.RawMessage(`["issue-1"]`)},
	}
	must(t, checkAssertion(validReport, nil))
	script := "#!/bin/sh\necho '{\"ok\":false,\"contract_version\":1,\"findings\":[\"issue-1\"],\"count\":1}'\nexit 78\n"
	raw, runErr, obs, evErr := runDemoHarness(t, script, validReport)
	if runErr != nil || evErr != nil {
		t.Fatalf("expected exit-78 report pass, got runErr=%v evErr=%v raw=%s", runErr, evErr, raw)
	}
	got := obs["TestDistill/case"][0]
	wantDigest, err := equalDigest(validReport.Equal)
	must(t, err)
	if got.Observed.Exit != 78 || got.Observed.Code != "" || got.Observed.Fields["count"] != float64(1) || !got.EqualMatched {
		t.Fatalf("unexpected exit-78 report observation: %+v", got)
	}
	if cause := mismatchCause(validReport, got, wantDigest); cause != "" {
		t.Fatalf("unexpected mismatch cause: %q", cause)
	}

	for name, bad := range map[string]Assertion{
		"exit-78-empty": {
			Args:     []string{"report", "--json"},
			Expected: Outcome{Exit: 78},
		},
		"exit-78-code-with-fields": {
			Args:     []string{"report", "--json"},
			Expected: Outcome{Exit: 78, Code: "DEMO_HUMAN", Fields: map[string]any{"count": float64(1)}},
		},
		"exit-2-no-code-with-fields": {
			Args:     []string{"inspect", "--json"},
			Expected: Outcome{Exit: 2, Fields: map[string]any{"pages": float64(1)}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if checkAssertion(bad, nil) == nil {
				t.Fatalf("accepted invalid non-zero assertion %s", name)
			}
		})
	}
}

func TestS4UnexpectedRefusalSurfacesExitAndCode(t *testing.T) {
	script := "#!/bin/sh\necho '{\"ok\":false,\"contract_version\":1,\"errors\":[{\"code\":\"DEMO_BAD\",\"message\":\"bad\",\"hint\":\"fix\"}]}' >&2\nexit 2\n"
	a := Assertion{
		Job:      "inspect",
		ID:       "ok",
		Args:     []string{"inspect", "--json"},
		Expected: Outcome{Exit: 0, Fields: map[string]any{"pages": float64(2)}},
		Equal:    map[string]json.RawMessage{"meta": json.RawMessage(`{"a":1}`)},
	}
	raw, runErr, obs, evErr := runDemoHarness(t, script, a)
	if runErr != nil || evErr != nil {
		t.Fatalf("expected clean observation for refusal mismatch, got runErr=%v evErr=%v raw=%s", runErr, evErr, raw)
	}
	got := obs["TestDistill/case"][0]
	if got.Observed.Exit != 2 || got.Observed.Code != "DEMO_BAD" {
		t.Fatalf("got observed %+v, want exit 2 code DEMO_BAD", got.Observed)
	}
	wantDigest, err := equalDigest(a.Equal)
	must(t, err)
	cause := mismatchCause(a, got, wantDigest)
	if cause != "exit 2 (code DEMO_BAD), want 0" {
		t.Fatalf("got cause %q, want %q", cause, "exit 2 (code DEMO_BAD), want 0")
	}
}

func TestS5TimeoutDiagnosticNamesDuration(t *testing.T) {
	script := "#!/bin/sh\nexec sleep 5\n"
	a := Assertion{
		Job:      "inspect",
		ID:       "slow",
		Args:     []string{"inspect", "--json"},
		Expected: Outcome{Fields: map[string]any{"pages": float64(1)}},
	}
	_, runErr, _, evErr := runDemoHarnessWithTimeout(t, script, a, 150*time.Millisecond)
	if runErr == nil || evErr == nil {
		t.Fatalf("expected timeout failure, got runErr=%v evErr=%v", runErr, evErr)
	}
	msg := evErr.Error()
	if !strings.Contains(msg, "inspect/slow [timeout]:") || !strings.Contains(msg, "150ms") {
		t.Fatalf("expected timeout diagnostic with duration, got %q", msg)
	}
	if strings.Contains(msg, "provider could not execute") {
		t.Fatalf("timeout masked by generic exec error: %q", msg)
	}
}

func TestS6MissingObservationsReportSpecificIDs(t *testing.T) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, e := range []event{
		{Action: "start"},
		{Action: "run", Test: "TestDistill"},
		{Action: "run", Test: "TestDistill/case"},
		{Action: "pass", Test: "TestDistill/case"},
		{Action: "pass", Test: "TestDistill"},
		{Action: "pass"},
	} {
		must(t, enc.Encode(e))
	}
	obs, err := readEvents(&buf)
	if err != nil {
		t.Fatalf("passing test with zero observations should defer to plan comparison, got %v", err)
	}
	if len(obs) != 0 {
		t.Fatalf("expected empty observations, got %+v", obs)
	}
	b := Binding{
		Required: map[string][]string{"inspect": {"count"}, "write": {"out"}},
	}
	p := Plan{
		Cases: []Case{{
			ID: "case",
			Assertions: []Assertion{
				{Job: "inspect", ID: "count"},
				{Job: "write", ID: "out"},
			},
		}},
	}
	report := compare(b, p, workspace.Receipt{}, nil, hash([]byte("tool")), obs)
	wantMissing := []string{"inspect/count", "write/out"}
	if !slices.Equal(report.Missing, wantMissing) {
		t.Fatalf("got missing %v, want %v", report.Missing, wantMissing)
	}
	summary := formatMissing(report)
	if !strings.Contains(summary, "inspect/count (no observation emitted)") || !strings.Contains(summary, "write/out (no observation emitted)") {
		t.Fatalf("unexpected missing summary: %q", summary)
	}
}

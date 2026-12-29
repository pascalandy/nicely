package live

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func TestEqualAndSHA256Validation(t *testing.T) {
	validSum := hash([]byte("abc"))
	okEqual := Assertion{
		Job:   "j",
		ID:    "eq-only",
		Args:  []string{"inspect", "--json"},
		Equal: map[string]json.RawMessage{"label": json.RawMessage(`"ok"`)},
	}
	must(t, checkAssertion(okEqual, nil))

	okSHA := Assertion{
		Job:      "j",
		ID:       "sha-ok",
		Args:     []string{"write", "--json"},
		Expected: Outcome{Files: map[string]File{"out.pdf": {Exists: true, SHA256: validSum}}},
	}
	must(t, checkAssertion(okSHA, nil))

	cases := map[string]Assertion{
		"equal-on-refusal": {
			Args:     []string{"inspect", "--json"},
			Expected: Outcome{Exit: 2, Code: "ERR_BAD"},
			Equal:    map[string]json.RawMessage{"x": json.RawMessage(`1`)},
		},
		"equal-empty-key": {
			Args:  []string{"inspect", "--json"},
			Equal: map[string]json.RawMessage{"": json.RawMessage(`1`)},
		},
		"equal-envelope-key": {
			Args:  []string{"inspect", "--json"},
			Equal: map[string]json.RawMessage{"ok": json.RawMessage(`true`)},
		},
		"equal-overlap-field": {
			Args:     []string{"inspect", "--json"},
			Expected: Outcome{Fields: map[string]any{"pages": float64(2)}},
			Equal:    map[string]json.RawMessage{"pages": json.RawMessage(`2`)},
		},
		"equal-invalid-json": {
			Args:  []string{"inspect", "--json"},
			Equal: map[string]json.RawMessage{"x": json.RawMessage(`{`)},
		},
		"equal-two-values": {
			Args:  []string{"inspect", "--json"},
			Equal: map[string]json.RawMessage{"x": json.RawMessage(`1 2`)},
		},
		"sha-uppercase": {
			Args:     []string{"write", "--json"},
			Expected: Outcome{Files: map[string]File{"out.pdf": {Exists: true, SHA256: strings.ToUpper(validSum)}}},
		},
		"sha-short": {
			Args:     []string{"write", "--json"},
			Expected: Outcome{Files: map[string]File{"out.pdf": {Exists: true, SHA256: "deadbeef"}}},
		},
		"sha-missing-file": {
			Args:     []string{"write", "--json"},
			Expected: Outcome{Files: map[string]File{"out.pdf": {Exists: false, SHA256: validSum}}},
		},
		"sha-folder": {
			Args:     []string{"write", "--json"},
			Expected: Outcome{Files: map[string]File{"sub/": {Exists: true, SHA256: validSum}}},
		},
	}
	for name, a := range cases {
		t.Run(name, func(t *testing.T) {
			if checkAssertion(a, nil) == nil {
				t.Fatalf("accepted invalid assertion %s", name)
			}
		})
	}
}

func TestReceiptV2EqualNoLeakAndResolve(t *testing.T) {
	w, err := workspace.Create(testutil.TempDir(t), "first")
	must(t, err)
	goPath, err := exec.LookPath("go")
	must(t, err)
	src := filepath.Join(w.Dir(), "source")
	put(t, filepath.Join(src, "go.mod"), "module example.com/fixture\n\ngo 1.27.0\n")
	put(t, filepath.Join(src, "main.go"), "package main\nfunc main(){}\n")
	build := workspace.Build{
		Go: goPath, Source: src, Package: "./main.go", Name: "ncly-example",
		Revision: strings.Repeat("b", 40),
		Sidecars: map[string][]byte{"ncly-example.toml": []byte("fixture")},
	}
	must(t, w.Build(t.Context(), build))
	verified, err := w.Verified()
	must(t, err)

	const secretPhrase = "top-secret-equal-value"
	outSum := hash([]byte("file-body"))
	b := Binding{
		Attempt: "first", Tool: "example", Version: "1", Executable: "example",
		SelectionSHA256: strings.Repeat("a", 64),
		Required:        map[string][]string{"read": {"exact"}},
		Coverage:        []inventory.Coverage{approved("read", "exact", "read")},
	}
	a := Assertion{
		Job:      "read",
		ID:       "exact",
		Args:     []string{"read", "in.txt", "--json"},
		Expected: Outcome{Files: map[string]File{"out.txt": {Exists: true, SHA256: outSum}}},
		Equal:    map[string]json.RawMessage{"secret": json.RawMessage(`"` + secretPhrase + `"`)},
	}
	p := Plan{
		Program:  filepath.Join(src, "main.go"),
		Fixtures: map[string][]byte{"in.txt": []byte("in")},
		Cases:    []Case{{ID: "c1", Assertions: []Assertion{a}}},
	}
	must(t, os.Chmod(p.Program, 0o700))
	tool, err := fileHash(p.Program)
	must(t, err)
	given, err := inputsOf(p)
	must(t, err)
	eqDigest, err := equalDigest(a.Equal)
	must(t, err)

	obs := observation{
		Job: a.Job, ID: a.ID, Observed: a.Expected,
		AuditSHA256: hash([]byte("audit")), EqualDigest: eqDigest, EqualMatched: true,
	}
	report := compare(b, p, verified, given, tool, map[string][]observation{"TestDistill/c1": {obs}})
	if len(report.Receipts) != 1 || len(report.Missing) != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
	report.Clean = true
	report.Receipts[0].Clean = true
	must(t, saveReport(w, &report))
	r := report.Receipts[0]
	if r.FormatVersion != ReceiptFormatVersion || r.EqualDigest != eqDigest || !r.EqualMatched {
		t.Fatalf("unexpected receipt metadata: %+v", r)
	}
	rawReceipt, err := os.ReadFile(filepath.Join(w.Dir(), r.Audit))
	must(t, err)
	if bytes.Contains(rawReceipt, []byte(secretPhrase)) {
		t.Fatal("raw Equal value leaked into persisted receipt")
	}
	must(t, Resolve(w, b, p, a, r))

	// Stale format v1 receipts must be rejected cleanly.
	v1 := r
	v1.FormatVersion = 1
	if err := Resolve(w, b, p, a, v1); err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("expected v1 version refusal, got %v", err)
	}

	// Tampered Equal or File.SHA256 must be rejected.
	changedEqual := a
	changedEqual.Equal = map[string]json.RawMessage{"secret": json.RawMessage(`"other"`)}
	if Resolve(w, b, p, changedEqual, r) == nil {
		t.Fatal("accepted receipt for changed Equal expectation")
	}
	changedSHA := a
	changedSHA.Expected.Files = map[string]File{"out.txt": {Exists: true, SHA256: strings.Repeat("0", 64)}}
	if Resolve(w, b, p, changedSHA, r) == nil {
		t.Fatal("accepted receipt for changed File.SHA256")
	}
}

func TestReadEventsDiagnosticsAndMismatchCauses(t *testing.T) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, e := range []event{
		{Action: "start"},
		{Action: "run", Test: "TestDistill"},
		{Action: "run", Test: "TestDistill/read"},
		{Action: "output", Test: "TestDistill/read", Output: "=== RUN   TestDistill/read\n"},
		{Action: "output", Test: "TestDistill/read", Output: "    raw provider output: SECRET_LEAK_TOKEN_999\n"},
		{Action: "output", Test: "TestDistill/read", Output: "    harness_test.go:88: DISTILL_DIAGNOSTIC read/count [answer_schema]: at / (keyword /then/required)\n"},
		{Action: "fail", Test: "TestDistill/read"},
	} {
		must(t, enc.Encode(e))
	}
	_, err := readEvents(&buf)
	if err == nil || !strings.Contains(err.Error(), "TestDistill/read") || !strings.Contains(err.Error(), "read/count [answer_schema]: at / (keyword /then/required)") {
		t.Fatalf("unexpected diagnostic error: %v", err)
	}
	if strings.Contains(err.Error(), "SECRET_LEAK_TOKEN_999") {
		t.Fatalf("stray output leaked into diagnostic error: %v", err)
	}

	base := Assertion{
		Job: "j", ID: "id",
		Expected: Outcome{
			Exit:   0,
			Fields: map[string]any{"pages": float64(2)},
			Files:  map[string]File{"a.pdf": {Exists: true, Prefix: "2550", Same: true, SHA256: strings.Repeat("a", 64)}},
		},
	}
	obs := observation{Job: "j", ID: "id", Observed: Outcome{
		Exit:   0,
		Fields: map[string]any{"pages": float64(2)},
		Files:  map[string]File{"a.pdf": {Exists: true, Prefix: "2550", Same: true, SHA256: strings.Repeat("a", 64)}},
	}}
	for _, tc := range []struct {
		name string
		edit func(*observation)
		want string
	}{
		{"exit", func(o *observation) { o.Observed.Exit = 2 }, "exit 2, want 0"},
		{"code", func(o *observation) { o.Observed.Code = "BAD" }, `code "BAD", want ""`},
		{"field", func(o *observation) { o.Observed.Fields = map[string]any{"pages": float64(3)} }, "field pages=3, want 2"},
		{"exists", func(o *observation) { o.Observed.Files = map[string]File{"a.pdf": {}} }, "file a.pdf Exists=false, want true"},
		{"prefix", func(o *observation) {
			f := o.Observed.Files["a.pdf"]
			f.Prefix = "0000"
			o.Observed.Files = map[string]File{"a.pdf": f}
		}, `file a.pdf Prefix="0000", want "2550"`},
		{"same", func(o *observation) {
			f := o.Observed.Files["a.pdf"]
			f.Same = false
			o.Observed.Files = map[string]File{"a.pdf": f}
		}, "file a.pdf Same=false, want true"},
		{"sha", func(o *observation) {
			f := o.Observed.Files["a.pdf"]
			f.SHA256 = strings.Repeat("b", 64)
			o.Observed.Files = map[string]File{"a.pdf": f}
		}, "file a.pdf SHA256="},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copyObs := obs
			tc.edit(&copyObs)
			if got := mismatchCause(base, copyObs, ""); !strings.Contains(got, tc.want) {
				t.Fatalf("got %q, want substring %q", got, tc.want)
			}
		})
	}
}

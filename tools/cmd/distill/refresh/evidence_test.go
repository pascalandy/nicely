package refresh

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"

	"github.com/pascalandy/nicely/tools/cmd/distill/live"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

// Exercise live.Resolve offline with synthetic artifacts. No executable is launched.
func proof(t *testing.T, request Request) Evidence {
	t.Helper()
	const attempt = "first"
	w, err := workspace.Create(testutil.TempDir(t), attempt)
	if err != nil {
		t.Fatal(err)
	}
	encode := func(v any) []byte {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	write := func(name string, data []byte) string {
		path := filepath.Join(w.Dir(), name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	var owner struct{ Nonce string }
	raw, err := os.ReadFile(filepath.Join(w.Dir(), ".owner.json"))
	if err != nil || json.Unmarshal(raw, &owner) != nil {
		t.Fatal("workspace owner")
	}
	data := []byte("fixture")
	build := workspace.Receipt{Attempt: attempt, Nonce: owner.Nonce, Revision: strings.Repeat("a", 40)}
	build.Executable, build.SHA256 = write("bin/ncly-qpdf", data), hash(data)
	build.Sidecars = map[string]string{write("bin/ncly-qpdf.toml", data): hash(data)}
	write("build.json", encode(build))
	plan := live.Plan{Build: workspace.Build{Revision: build.Revision}, Program: write("qpdf", data), Fixtures: map[string][]byte{"in": data}}
	e := Evidence{Attempt: attempt, Workspace: w}
	for name, file := range request.Old.(fstest.MapFS) {
		write("records/"+name, file.Data)
	}
	write("records/selection.sha256", []byte(request.SelectionSHA256))
	request.Evidence = e
	binding, err := Candidate(request, filepath.Dir(w.Dir()))
	if err != nil {
		t.Fatal(err)
	}
	if binding.Repository != filepath.Dir(w.Dir()) || binding.Attempt != attempt ||
		len(binding.Required) != 2 || binding.Coverage[0].Source != "page-count" || binding.SelectionSHA256 != request.SelectionSHA256 {
		t.Fatalf("candidate lost the approved scope: %+v", binding)
	}
	programs := map[string]live.Companion{}
	plan.Programs = map[string]string{}
	for name, version := range binding.Programs {
		plan.Programs[name] = write(name, data)
		programs[name] = live.Companion{Version: version, SHA256: hash(data)}
	}
	for _, a := range []live.Assertion{
		{Job: "invalid-pdf", ID: "invalid-pdf", Args: []string{"check", "in", "--json"}, Expected: live.Outcome{Code: "QPDF_INVALID_PDF", Exit: 2}},
		{Job: "page-count", ID: "page-count", Args: []string{"inspect", "page-count", "in", "--json"}, Expected: live.Outcome{Fields: map[string]any{"pages": float64(2)}}},
	} {
		plan.Cases = append(plan.Cases, live.Case{ID: a.ID, Assertions: []live.Assertion{a}})
		r := live.Receipt{
			FormatVersion: live.ReceiptFormatVersion, ContractVersion: 1, SelectionSHA256: binding.SelectionSHA256, Attempt: attempt, Target: attempt + "/target/" + hash([]byte(build.Nonce)),
			Tool: "qpdf", ToolVersion: binding.Version, ToolSHA256: hash(data), Revision: build.Revision, BinarySHA256: hash(data),
			Sidecars: map[string]string{"ncly-qpdf.toml": hash(data)}, Scope: binding.Required,
			Inputs: map[string]string{"in": hash(data)}, Job: a.Job, Assertion: a.ID, Test: "TestDistill/" + a.ID, Expected: a.Expected, Observed: a.Expected,
			Programs: programs, Passed: true, Clean: true, AuditSHA256: hash(data), SemanticsSHA256: hash(encode(a)),
		}
		raw := encode(r)
		r.Audit = "evidence/live/observations/" + hash(raw) + ".json"
		write(r.Audit, raw)
		e.Receipts = append(e.Receipts, r)
	}
	e.Plan = plan
	return e
}

func TestProse(t *testing.T) {
	r := request(snapshot("1", "invalid-pdf", "page-count"))
	r.Evidence = proof(t, r)
	edit(r.Old.(fstest.MapFS), "progress.toml", strings.Repeat("b", 40), strings.Repeat("c", 40))
	got, err := Compare(r)
	if err != nil || got.Verdict != "widen" || len(got.Jobs["page-count"].Assertions) != 1 {
		t.Fatalf("compatible assertions: %+v %v", got, err)
	}
	next := request(snapshot("2", "page-count", "invalid-pdf"))
	next.Evidence = r.Evidence
	got, err = Compare(next)
	if err != nil || got.Verdict != "update" || got.Jobs["page-count"].Reason != "tool-version-changed" || got.Jobs["page-count"].PriorVersion != "1" {
		t.Fatalf("historical proof: %+v %v", got, err)
	}
	r.Evidence.Plan.Cases[0].Skip = true
	got, err = Compare(r)
	if err != nil || got.Verdict != "update" || got.Jobs["invalid-pdf"].Status != "implemented" || got.Jobs["page-count"].Status != "tested" {
		t.Fatalf("skipped assertion: %+v %v", got, err)
	}
	r.Evidence.Plan.Cases[0].Skip = false
	r.Evidence.Plan.Fixtures["in"] = []byte("changed")
	got, err = Compare(r)
	if err != nil || got.Verdict != "update" || got.Jobs["page-count"].Assertions != nil || got.Jobs["page-count"].Diagnostic == nil || got.Jobs["page-count"].Diagnostic.Field != "inputs" {
		t.Fatalf("stale evidence: %+v %v", got, err)
	}
}

func TestCandidate(t *testing.T) {
	r := request(snapshot("2", "page-count", "invalid-pdf"))
	r.Evidence = proof(t, r)
	repo := filepath.Dir(r.Evidence.Workspace.Dir())
	r.Evidence.Receipts = nil
	b, err := Candidate(r, repo)
	if err != nil || b.Version != "2" || b.Tool != "qpdf" || b.Executable != "qpdf" {
		t.Fatalf("candidate from pinned inventory: %+v %v", b, err)
	}
	for _, change := range []func(*Request){
		func(r *Request) { r.InventorySHA256 = "" },
		func(r *Request) { r.SelectionSHA256 = "" },
		func(r *Request) { r.Evidence.Attempt = "foreign" },
		func(r *Request) { r.Access = false },
	} {
		bad := r
		change(&bad)
		if _, err := Candidate(bad, repo); err == nil {
			t.Fatal("accepted invalid candidate")
		}
	}
	if _, err := Candidate(r, "relative"); err == nil {
		t.Fatal("accepted relative checkout")
	}
}

func TestDiagnostic(t *testing.T) {
	r := request(snapshot("1", "page-count", "invalid-pdf"))
	r.Evidence = proof(t, r)
	first := r.Evidence.Receipts[0]
	for _, reason := range []string{"missing-evidence", "duplicate-receipt", "invalid-evidence"} {
		r.Evidence.Receipts = nil
		field := "receipt"
		switch reason {
		case "duplicate-receipt":
			r.Evidence.Receipts = []live.Receipt{first, first}
		case "invalid-evidence":
			first.Target, field = "/private/unknown", "attempt or target"
			r.Evidence.Receipts = []live.Receipt{first}
		}
		got, err := Compare(r)
		d := got.Jobs[first.Job]
		if err != nil || d.Reason != reason || d.Diagnostic == nil || d.Diagnostic.Assertion != first.Assertion || d.Diagnostic.Field != field || d.Diagnostic.Fix == "" {
			t.Errorf("%s: %+v %v", reason, d.Diagnostic, err)
		}
	}
	v1 := first
	v1.FormatVersion = 1
	r.Evidence.Receipts = []live.Receipt{v1}
	if _, err := Compare(r); err == nil || !strings.Contains(err.Error(), "migration") {
		t.Fatalf("expected stale v1 receipt refusal, got %v", err)
	}
}

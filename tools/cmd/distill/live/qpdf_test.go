package live

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func TestLiveQPDF(t *testing.T) {
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		t.Skip("set NCLY_DISTILL_LIVE=1 for real local qpdf verification")
	}
	program, err := exec.LookPath("qpdf")
	must(t, err)
	goPath, err := exec.LookPath("go")
	must(t, err)
	repo, err := filepath.Abs("../../../..")
	must(t, err)
	repo, err = filepath.EvalSymlinks(repo)
	must(t, err)
	revision, err := sourceRevision(t.Context(), repo)
	must(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	dir := filepath.Join(base, "qpdf-proof")
	input := filepath.Join(base, "input")
	versions := "format_version=1\ncontract_version=1\n"
	versionOut, err := exec.CommandContext(t.Context(), program, "--version").Output()
	must(t, err)
	words := strings.Fields(string(versionOut))
	if len(words) < 3 || words[0] != "qpdf" || words[1] != "version" {
		t.Fatal("unexpected qpdf version output")
	}
	version := words[2]
	source := "page-count\ninvalid-pdf\nrewrite\n"
	put(t, filepath.Join(input, "source.txt"), source)
	inv := versions + "[tool]\nrequested='qpdf'\npublic_name='qpdf'\nexecutable='qpdf'\nversion='" + version + "'\n"
	inv += "[[sources]]\nid='help'\nkind='help'\nlocation='source.txt'\nrevision='" + version + "'\nsha256='" + hash([]byte(source)) + "'\nitems=['source-page-count','source-invalid-pdf','source-rewrite','source-dry-run','source-occupied']\n"
	for _, id := range []string{"page-count", "invalid-pdf", "rewrite"} {
		inv += "[[jobs]]\nid='" + id + "'\nclass='command'\ndepends_on=[]\n"
		inv += "[[coverage]]\nid='source-" + id + "'\nsource_id='help'\nkind='operation'\nsource='" + id + "'\nflags=[]\ntarget='result'\njob='" + id + "'\n"
	}
	// A job that writes has one assertion for each variant of its effect.
	for _, id := range []string{"dry-run", "occupied"} {
		inv += "[[coverage]]\nid='source-" + id + "'\nsource_id='help'\nkind='flag'\nsource='rewrite'\nflags=['--" + id + "']\ntarget='variant'\nname='" + id + "'\nassertion='" + id + "'\njob='rewrite'\n"
	}
	put(t, filepath.Join(input, "inventory.toml"), inv)
	sel := versions + "inventory_sha256='" + hash([]byte(inv)) + "'\nrequest='Count pages and reject invalid PDF'\n[[waves]]\nid=1\nchosen='Count pages and reject invalid PDF'\nselected=['page-count','invalid-pdf','rewrite']\n"
	put(t, filepath.Join(input, "selection.toml"), sel)
	cli := func(args ...string) ([]byte, error) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), goPath, append([]string{"run", "./cmd/distill"}, args...)...)
		cmd.Dir = filepath.Join(repo, "tools")
		return cmd.CombinedOutput()
	}
	out, err := cli("init", "qpdf", "--mode", "extend", "--attempt", "qpdf-proof", "--workspace", dir, "--input", input, "--selection-sha256", hash([]byte(sel)), "--repo", repo)
	if err != nil {
		t.Fatalf("init: %v: %s", err, out)
	}
	w, err := workspace.Open(dir, "qpdf-proof")
	must(t, err)
	p := Plan{
		Build: workspace.Build{Go: goPath, Package: "./providers/qpdf/cmd/ncly-qpdf", Name: "ncly-qpdf", Revision: revision},
		Go:    goPath, Program: program, Fixtures: map[string][]byte{"two.pdf": twoPagePDF(), "invalid.pdf": []byte("invalid PDF\n"), "kept.pdf": []byte("kept\n")},
		Cases: []Case{{ID: "qpdf", Assertions: append([]Assertion{
			{Job: "page-count", ID: "page-count", Args: []string{"inspect", "page-count", "two.pdf", "--json"}, Expected: Outcome{Fields: map[string]any{"pages": float64(2)}}},
			{Job: "invalid-pdf", ID: "invalid-pdf", Args: []string{"check", "invalid.pdf", "--json"}, Expected: Outcome{Exit: 2, Code: "QPDF_INVALID_PDF"}},
		}, rewriteAssertions()...)}},
	}
	savePlan := func() {
		t.Helper()
		raw, err := json.Marshal(p)
		must(t, err)
		put(t, filepath.Join(w.Dir(), "live.json"), string(raw))
	}
	savePlan()
	// A changed selection must fail before building.
	put(t, filepath.Join(w.Dir(), "records/selection.sha256"), strings.Repeat("0", 64))
	if _, err := cli("live", "qpdf", "--workspace", dir); err == nil {
		t.Fatal("dispatcher accepted a changed selection")
	}
	if _, err := os.Stat(filepath.Join(w.Dir(), "build.json")); !os.IsNotExist(err) {
		t.Fatal("selection rejection built a provider")
	}
	put(t, filepath.Join(w.Dir(), "records/selection.sha256"), hash([]byte(sel))+"\n")
	p.Build.Revision = strings.Repeat("0", 40)
	savePlan()
	if output, err := cli("live", "qpdf", "--workspace", dir); err == nil {
		t.Fatalf("dispatcher credited false source revision: %s", output)
	}
	p.Build.Revision = revision
	savePlan()
	sibling := filepath.Join(base, "sibling.pdf")
	put(t, sibling, "untouched")
	shadow := filepath.Join(w.Dir(), "core/qpdf")
	put(t, shadow, "#!/bin/sh\nprintf changed > '"+sibling+"'\n")
	must(t, os.Chmod(shadow, 0o700))
	out, err = cli("live", "qpdf", "--workspace", dir)
	if err != nil {
		t.Fatalf("live: %v: %s", err, out)
	}
	data, err := os.ReadFile(sibling)
	must(t, err)
	if string(data) != "untouched" {
		t.Fatal("stray core/qpdf substituted for verified upstream")
	}
	var report Report
	must(t, json.Unmarshal(out, &report))
	if !report.Clean || len(report.Receipts) != 5 || len(report.Missing) != 0 {
		t.Fatalf("incomplete proof: %+v", report)
	}
	for _, receipt := range report.Receipts {
		if receipt.Revision != revision || !receipt.Passed || !receipt.Clean || len(receipt.Sidecars) < 3 {
			t.Fatalf("invalid receipt: %+v", receipt)
		}
		t.Logf("%s: exit=%d code=%q fields=%v files=%v passed=%t clean=%t qpdf=%s revision=%s", receipt.Assertion, receipt.Observed.Exit, receipt.Observed.Code, receipt.Observed.Fields, receipt.Observed.Files, receipt.Passed, receipt.Clean, receipt.ToolVersion, receipt.Revision)
	}
	checkFinish(t, cli, dir, hash([]byte(sel)), revision, version)
	// A stored result follows the assertion when its case moves, but never follows a changed binary.
	b := Binding{Repository: repo, Attempt: "qpdf-proof", Tool: "qpdf", Executable: "qpdf", Version: version, SelectionSHA256: hash([]byte(sel)), Required: map[string][]string{}}
	for _, a := range p.Cases[0].Assertions {
		b.Coverage = append(b.Coverage, approved(a.Job, a.ID, a.Job))
		b.Required[a.Job] = append(b.Required[a.Job], a.ID)
	}
	p.Cases[0].ID = "moved"
	a := p.Cases[0].Assertions[0]
	r := report.Receipts[0]
	must(t, Resolve(w, b, p, a, r))
	put(t, filepath.Join(dir, "bin/ncly-qpdf"), "changed")
	if Resolve(w, b, p, a, r) == nil {
		t.Fatal("accepted changed binary")
	}
	p.Cases[0].Assertions = []Assertion{a}
	partial, err := Run(t.Context(), w, b, p)
	if err == nil || !partial.Clean || len(partial.Receipts) != 1 || !partial.Receipts[0].Passed || !slices.Equal(partial.Missing, []string{"invalid-pdf/invalid-pdf", "rewrite/dry-run", "rewrite/occupied", "rewrite/rewrite"}) {
		t.Fatalf("partial: %+v, %v", partial, err)
	}
	// A dry run that writes nothing cannot prove a written file. A failed harness credits nothing.
	wrong := rewriteAssertions()[1]
	wrong.Expected.Files = map[string]File{"out.pdf": {Exists: true}}
	p.Cases[0].Assertions = []Assertion{a, wrong}
	if got, err := Run(t.Context(), w, b, p); err == nil || !got.Clean || len(got.Receipts) != 2 || got.Receipts[1].Passed || !slices.Contains(got.Missing, "rewrite/dry-run") {
		t.Fatalf("credited an absent file: %+v, %v", got, err)
	}
	p.Cases[0].Assertions = []Assertion{a}
	for _, mode := range []string{"skip", "empty"} {
		p.Cases[0].Skip = mode == "skip"
		if mode == "empty" {
			p.Filter = "^Absent$"
		}
		if got, err := Run(t.Context(), w, b, p); err == nil || len(got.Receipts) != 0 || !got.Clean {
			t.Fatalf("%s: %+v, %v", mode, got, err)
		}
	}
}

func twoPagePDF() []byte {
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Count 2 /Kids [3 0 R 4 0 R] >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] >>"}
	offsets := []int{}
	for i, object := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := b.Len()
	b.WriteString("xref\n0 5\n0000000000 65535 f \n")
	for _, offset := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)
	return []byte(b.String())
}

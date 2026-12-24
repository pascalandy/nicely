package live

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"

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
	base, err := filepath.EvalSymlinks(testutil.TempDir(t))
	must(t, err)
	dir := filepath.Join(base, "qpdf-proof")
	input := filepath.Join(base, "input")
	versions := "format_version=1\ncontract_version=1\n"
	versionOut, err := exec.CommandContext(t.Context(), program, "--version").Output()
	must(t, err)
	version := versionIn(string(versionOut), "qpdf")
	jobs := []string{"inspect-page-count", "check", "rewrite-copy"}
	source := "three jobs of qpdf\n"
	put(t, filepath.Join(input, "source.txt"), source)
	inv := versions + "[tool]\nrequested='qpdf'\npublic_name='qpdf'\nexecutable='qpdf'\nversion='" + version + "'\n"
	inv += "[[sources]]\nid='help'\nkind='help'\nlocation='source.txt'\nrevision='" + version + "'\nsha256='" + hash([]byte(source)) + "'\n"
	inv += "items=['source-inspect-page-count','source-check','source-rewrite-copy']\n"
	for _, id := range jobs {
		inv += "[[jobs]]\nid='" + id + "'\nclass='command'\ndepends_on=[]\n"
		inv += "[[coverage]]\nid='source-" + id + "'\nsource_id='help'\nkind='operation'\nsource='" + id + "'\nflags=[]\ntarget='result'\njob='" + id + "'\n"
	}
	// The inventory approves one ID for each job. The committed plan adds a refusal, a dry run and an occupied output.
	put(t, filepath.Join(input, "inventory.toml"), inv)
	sel := versions + "inventory_sha256='" + hash([]byte(inv)) + "'\nrequest='Count, check and rewrite a PDF'\n[[waves]]\nid=1\nchosen='Count, check and rewrite a PDF'\nselected=['inspect-page-count','check','rewrite-copy']\n"
	put(t, filepath.Join(input, "selection.toml"), sel)
	repo = readyFixture(t, repo, filepath.Join(base, "candidate"), input, hash([]byte(sel)), fixtureProgress(hash([]byte(sel)), version))
	revision, err := sourceRevision(t.Context(), repo)
	must(t, err)
	cli := func(args ...string) ([]byte, error) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), goPath, append([]string{"run", "./cmd/distill"}, args...)...)
		cmd.Dir = filepath.Join(repo, "tools")
		return cmd.CombinedOutput()
	}
	out, err := cli("start", "qpdf", "--mode", "extend", "--workspace", dir, "--input", input, "--repo", repo)
	if err != nil {
		t.Fatalf("start: %v: %s", err, out)
	}
	w, err := workspace.Open(dir, "qpdf-proof")
	must(t, err)
	// The workspace holds the run settings. The cases come from providers/qpdf/live.json at HEAD.
	p := Plan{Build: workspace.Build{Go: goPath, Package: "./providers/qpdf/cmd/ncly-qpdf", Name: "ncly-qpdf", Revision: revision}, Go: goPath, Program: program}
	savePlan := func(p Plan) {
		t.Helper()
		raw, err := json.Marshal(p)
		must(t, err)
		put(t, filepath.Join(w.Dir(), "live.json"), string(raw))
	}
	full := p
	must(t, PinnedPlan(t.Context(), repo, "qpdf", &full))
	// A changed selection, a false revision and cases of the workspace must fail before building.
	savePlan(p)
	put(t, filepath.Join(w.Dir(), "records/selection.sha256"), strings.Repeat("0", 64))
	if _, err := cli("verify", "qpdf", "--workspace", dir); err == nil {
		t.Fatal("dispatcher accepted a changed selection")
	}
	put(t, filepath.Join(w.Dir(), "records/selection.sha256"), hash([]byte(sel))+"\n")
	false1 := p
	false1.Build.Revision = strings.Repeat("0", 40)
	for _, refused := range []Plan{false1, full} {
		savePlan(refused)
		if output, err := cli("verify", "qpdf", "--workspace", dir); err == nil {
			t.Fatalf("dispatcher credited a false revision or unpinned cases: %s", output)
		}
	}
	if _, err := os.Stat(filepath.Join(w.Dir(), "build.json")); !os.IsNotExist(err) {
		t.Fatal("a refused plan built a provider")
	}
	savePlan(p)
	put(t, filepath.Join(dir, "records/progress.toml"), fixtureProgress(hash([]byte(sel)), version))
	sibling := filepath.Join(base, "sibling.pdf")
	put(t, sibling, "untouched")
	shadow := filepath.Join(w.Dir(), "core/qpdf")
	put(t, shadow, "#!/bin/sh\nprintf changed > '"+sibling+"'\n")
	must(t, os.Chmod(shadow, 0o700))
	out, err = cli("verify", "qpdf", "--workspace", dir)
	if err != nil {
		t.Fatalf("verify: %v: %s", err, out)
	}
	data, err := os.ReadFile(sibling)
	must(t, err)
	if string(data) != "untouched" {
		t.Fatal("stray core/qpdf substituted for verified upstream")
	}
	var verdict struct {
		Ready  bool
		Report Report
	}
	must(t, json.Unmarshal(out, &verdict))
	report := verdict.Report
	if !verdict.Ready || !report.Clean || len(report.Receipts) != 6 || len(report.Missing) != 0 {
		t.Fatalf("incomplete proof: %+v", verdict)
	}
	for _, receipt := range report.Receipts {
		if receipt.Revision != revision || !receipt.Passed || !receipt.Clean || len(receipt.Sidecars) < 3 {
			t.Fatalf("invalid receipt: %+v", receipt)
		}
		t.Logf("%s: exit=%d code=%q fields=%v files=%v qpdf=%s", receipt.Assertion, receipt.Observed.Exit, receipt.Observed.Code, receipt.Observed.Fields, receipt.Observed.Files, receipt.ToolVersion)
	}
	checkFinish(t, cli, dir)
	out, err = cli("verify", "--offline", "qpdf")
	if err != nil {
		t.Fatalf("verify --offline: %v: %s", err, out)
	}
	t.Logf("candidate check: %s", out)
	// A stored result follows the assertion when its case moves, but never follows a changed binary.
	b := Binding{Repository: repo, Attempt: "qpdf-proof", Tool: "qpdf", Executable: "qpdf", Version: version, SelectionSHA256: hash([]byte(sel)), Required: map[string][]string{}}
	all := full.Cases[0].Assertions
	for _, job := range jobs {
		b.Coverage = append(b.Coverage, approved(job, job, job))
		b.Required[job] = []string{job}
	}
	full.Cases[0].ID = "moved"
	a, r := all[0], report.Receipts[0]
	must(t, Resolve(w, b, full, a, r))
	if _, err := cli("verify", "qpdf", "--workspace", dir, "--run", "^TestDistill$"); err == nil {
		t.Fatal("filtered verify returned ready")
	}
	put(t, filepath.Join(dir, "bin/ncly-qpdf"), "changed")
	if Resolve(w, b, full, a, r) == nil {
		t.Fatal("accepted changed binary")
	}
	full.Cases[0].Assertions = []Assertion{a}
	partial, err := Run(t.Context(), w, b, full)
	if err == nil || !partial.Clean || len(partial.Receipts) != 1 || !partial.Receipts[0].Passed || !slices.Equal(partial.Missing, []string{"check/check", "rewrite-copy/rewrite-copy"}) {
		t.Fatalf("partial: %+v, %v", partial, err)
	}
	// A dry run that writes nothing cannot prove a written file. An added assertion that fails blocks the proof.
	wrong := all[4]
	wrong.Expected.Files = map[string]File{"out.pdf": {Exists: true}}
	full.Cases[0].Assertions = []Assertion{a, wrong}
	if got, err := Run(t.Context(), w, b, full); err == nil || !got.Clean || len(got.Receipts) != 2 || got.Receipts[1].Passed || !slices.Contains(got.Missing, "rewrite-copy/dry-run") {
		t.Fatalf("credited an absent file: %+v, %v", got, err)
	}
	// A page count cannot prove the refusal of the check job: each job runs its own command.
	swapped := all[0]
	swapped.Job, swapped.ID = "check", "invalid-pdf"
	full.Cases[0].Assertions = []Assertion{swapped}
	if got, err := Run(t.Context(), w, b, full); err == nil || len(got.Receipts) != 0 || !got.Clean {
		t.Fatalf("credited another command: %+v, %v", got, err)
	}
	full.Cases[0].Assertions = []Assertion{a}
	for _, mode := range []string{"skip", "empty"} {
		full.Cases[0].Skip = mode == "skip"
		if mode == "empty" {
			full.Filter = "^Absent$"
		}
		if got, err := Run(t.Context(), w, b, full); err == nil || len(got.Receipts) != 0 || !got.Clean {
			t.Fatalf("%s: %+v, %v", mode, got, err)
		}
	}
}

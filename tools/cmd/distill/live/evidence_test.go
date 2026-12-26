package live

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"

	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func TestFreshEvents(t *testing.T) {
	const child = "TestDistill/read"
	obs := observation{"pages", "count", Outcome{Fields: map[string]any{"pages": float64(2)}, Files: map[string]File{"report (cached).pdf": {Exists: true}}}, hash([]byte("answer"))}
	raw, err := json.Marshal(obs)
	must(t, err)
	events := []event{{Action: "start"}, {Action: "run", Test: "TestDistill"}, {Action: "run", Test: child}, {Action: "output", Test: child, Output: "DISTILL_OBSERVATION " + string(raw)}, {Action: "pass", Test: child}, {Action: "pass", Test: "TestDistill"}, {Action: "pass"}}
	for _, test := range []string{"valid", "skipped", "cached", "empty", "orphan", "repeated", "unsuccessful"} {
		stream := append([]event{}, events...)
		switch test {
		case "skipped":
			stream[4].Action = "skip"
		case "cached":
			stream[6].Output = "(cached)"
		case "empty":
			stream = []event{events[0], events[6]}
		case "orphan":
			stream[2].Action = "output"
		case "repeated":
			stream = append(stream[:4:4], stream[3:]...)
		case "unsuccessful":
			stream[6].Action = "fail"
		}
		var buf bytes.Buffer
		for _, e := range stream {
			must(t, json.NewEncoder(&buf).Encode(e))
		}
		got, err := readEvents(&buf)
		if test == "valid" {
			must(t, err)
			if len(got[child]) != 1 {
				t.Fatal("lost observation")
			}
		} else if err == nil || len(got) > 0 {
			t.Errorf("%s credited: %v", test, got)
		}
	}
}

func TestSavedEvidence(t *testing.T) {
	w, err := workspace.Create(testutil.TempDir(t), "first")
	must(t, err)
	goPath, err := exec.LookPath("go")
	must(t, err)
	src := filepath.Join(w.Dir(), "source")
	put(t, filepath.Join(src, "go.mod"), "module example.com/fixture\n\ngo 1.27.0\n")
	put(t, filepath.Join(src, "main.go"), "package main\nfunc main(){}\n")
	build := workspace.Build{Go: goPath, Source: src, Package: "./main.go", Name: "ncly-example", Revision: strings.Repeat("b", 40), Sidecars: map[string][]byte{"ncly-example.toml": []byte("fixture")}}
	must(t, w.Build(t.Context(), build))
	verified, err := w.Verified()
	must(t, err)
	b := Binding{Attempt: "first", Tool: "example", Version: "1", Executable: "example", SelectionSHA256: strings.Repeat("a", 64), Required: map[string][]string{"bad": {"reject"}}, Coverage: []inventory.Coverage{approved("bad", "reject", "invalid-pdf")}}
	a := Assertion{Job: "bad", ID: "reject", Args: []string{"check", "bad.pdf", "--json"}, Expected: Outcome{Code: "QPDF_INVALID_PDF", Exit: 2}}
	p := Plan{Program: filepath.Join(src, "main.go"), Fixtures: map[string][]byte{"bad.pdf": []byte("data")}, Cases: []Case{{ID: "original", Assertions: []Assertion{a}}}}
	must(t, os.Chmod(p.Program, 0o700))
	tool, err := fileHash(p.Program)
	must(t, err)
	helper := filepath.Join(w.Dir(), "helper")
	put(t, helper, "second program")
	must(t, os.Chmod(helper, 0o700))
	b.Programs, p.Programs = map[string]string{"helper": "2"}, map[string]string{"helper": helper}
	java := fakeSettings(t)
	p.Settings = []string{java}
	p.Fixtures["one/file"], p.Fixtures["two/file"] = []byte("same"), []byte("same")
	given, err := inputsOf(p)
	must(t, err)
	o := observation{a.Job, a.ID, a.Expected, hash([]byte("private stderr"))}
	makeReport := func() Report {
		report := compare(b, p, verified, given, tool, map[string][]observation{"TestDistill/" + p.Cases[0].ID: {o}})
		report.identify([]installed{{}, {name: "helper", version: "2", hash: hash([]byte("second program"))}}, nil)
		return report
	}
	o.Observed.Exit = 1
	if len(makeReport().Missing) != 1 {
		t.Fatal("wrong exit accepted")
	}
	o.Observed = a.Expected
	report := makeReport()
	if len(report.Receipts) != 1 || len(report.Missing) != 0 {
		t.Fatalf("invalid result: %+v", report)
	}
	report.Receipts[0].Clean = true
	if saveReport(w, &report) == nil || report.Receipts[0].Audit != "" {
		t.Error("saved inconsistent cleanup")
	}
	report.Clean = true
	report.Receipts[0].Clean = true
	must(t, saveReport(w, &report))
	r := report.Receipts[0]
	raw, err := os.ReadFile(filepath.Join(w.Dir(), r.Audit))
	must(t, err)
	if bytes.Contains(raw, []byte("private stderr")) {
		t.Fatal("raw diagnostic leaked")
	}
	p.Cases[0].ID = "moved"
	must(t, Resolve(w, b, p, a, r))
	if len(r.Inputs) != len(p.Fixtures)+len(p.Settings) {
		t.Fatal("extra receipt inputs without SysFS")
	}
	p.SysFS = "one"
	if Resolve(w, b, p, a, r) == nil {
		t.Fatal("accepted a receipt without SysFS")
	}
	given, err = inputsOf(p)
	must(t, err)
	mounted := makeReport()
	if len(mounted.Receipts) != 1 {
		t.Fatal("missing SysFS receipt")
	}
	mounted.Clean, mounted.Receipts[0].Clean = true, true
	must(t, saveReport(w, &mounted))
	must(t, Resolve(w, b, p, a, mounted.Receipts[0]))
	for _, folder := range []sysFolder{"two", ""} {
		p.SysFS = folder
		if Resolve(w, b, p, a, mounted.Receipts[0]) == nil {
			t.Fatal("accepted a different SysFS")
		}
	}
	p.SysFS = ""
	must(t, os.Chmod(p.Program, 0o600))
	if Resolve(w, b, p, a, r) == nil {
		t.Error("accepted a tool without execution permission")
	}
	must(t, os.Chmod(p.Program, 0o700))
	// The receipt names the bytes and the version of each second program.
	other := b
	for _, programs := range []map[string]string{nil, {"helper": "3"}, {"helper": "2", "more": "1"}} {
		if other.Programs = programs; Resolve(w, other, p, a, r) == nil {
			t.Errorf("accepted the second programs %v", programs)
		}
	}
	put(t, helper, "another program")
	if Resolve(w, b, p, a, r) == nil {
		t.Error("accepted a changed second program")
	}
	put(t, helper, "second program")
	must(t, os.Chmod(helper, 0o600))
	if Resolve(w, b, p, a, r) == nil {
		t.Error("accepted a second program without execution permission")
	}
	must(t, os.Chmod(helper, 0o700))
	must(t, Resolve(w, b, p, a, r))
	// The receipt covers the bytes of the settings that the plan names.
	fewer := p
	fewer.Settings = nil
	if Resolve(w, b, fewer, a, r) == nil {
		t.Error("accepted a plan without the settings of the receipt")
	}
	put(t, filepath.Join(java, "security/java.security"), "other")
	if Resolve(w, b, p, a, r) == nil {
		t.Error("accepted changed settings")
	}
	put(t, filepath.Join(java, "security/java.security"), "rule")
	must(t, Resolve(w, b, p, a, r))
	changed := a
	changed.ID = "different"
	if Resolve(w, b, p, changed, r) == nil {
		t.Fatal("changed assertion")
	}
	foreign := b
	foreign.Attempt = "other"
	if Resolve(w, foreign, p, a, r) == nil {
		t.Fatal("foreign attempt")
	}
	put(t, filepath.Join(w.Dir(), "bin", "ncly-example.toml"), "changed")
	if Resolve(w, b, p, a, r) == nil {
		t.Fatal("changed sidecar")
	}
}

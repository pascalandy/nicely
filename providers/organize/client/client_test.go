package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func loadRegistry(t *testing.T) (contract.Registry, []byte) {
	t.Helper()
	manifestBytes, err := os.ReadFile(filepath.Join("..", "manifest.toml"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := contract.ParseManifest(manifestBytes, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry(), manifestBytes
}

func verdict(r contract.Registry, out contract.Outcome) contract.Verdict {
	return r.Finish(out, func(code contract.Code) contract.Problem { return contract.Problem{Code: code} }).Verdict
}

func TestReport(t *testing.T) {
	rules := []rule{{Actions: []map[string]string{{"copy": "dest.txt"}}}}
	const start = "{\"type\":\"START\",\"simulate\":true}\n"
	const runStart = "{\"type\":\"START\",\"simulate\":false}\n"
	const end = `{"type":"REPORT","success_count":1,"error_count":0}`
	for _, bad := range []string{
		"", start, end, start + "{}", start + end + "\n{}",
		start + `{"type":"REPORT","error_count":1,"success_count":0}`,
		start + `{"type":"REPORT","error_count":0,"success_count":1,"fail":true}`,
		start + "{\"type\":\"MSG\",\"level\":\"error\",\"path\":\"b.csv\",\"msg\":\"boom\"}\n" + `{"type":"REPORT","success_count":0,"error_count":1}`,
		start + "{\"type\":\"MSG\",\"msg\":\"moving\"}\n" + end,
		start + "{\"type\":\"MSG\",\"path\":\"\",\"msg\":\"moving\"}\n" + end,
		start + "{\"type\":\"MSG\",\"path\":\"  \\t \",\"msg\":\"moving\"}\n" + end,
		start + "{\"type\":\"MSG\",\"path\":\"a.txt\"}\n" + end,
		start + "{\"type\":\"MSG\",\"path\":\"a.txt\",\"msg\":\"\"}\n" + end,
		start + "{\"type\":\"MSG\",\"path\":\"a.txt\",\"msg\":\" \\n \"}\n" + end,
	} {
		if _, ok := report(bad, true, "", rules, reportText{conflict: "conflict", invalid: "invalid"}); ok {
			t.Errorf("accepted %q", bad)
		}
	}
	for _, badRun := range []string{
		runStart + `{"type":"REPORT","success_count":1,"error_count":0}`,
		runStart + "{\"type\":\"MSG\",\"level\":\"info\",\"path\":\"a.txt\",\"msg\":\"Renaming\"}\n" + `{"type":"REPORT","success_count":1,"error_count":1}`,
		runStart + "{\"type\":\"MSG\",\"level\":\"error\",\"path\":\"b.csv\",\"msg\":\"boom\"}\n" + `{"type\":\"REPORT","success_count":1,"error_count":1}`,
	} {
		if _, ok := report(badRun, false, "", rules, reportText{conflict: "conflict", invalid: "invalid"}); ok {
			t.Errorf("accepted bad run %q", badRun)
		}
	}
	stage := filepath.Join(t.TempDir(), ".ncly-organize-stage")
	if err := os.Mkdir(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, badStage := range []string{
		runStart + "{\"type\":\"MSG\",\"path\":\"a.txt\",\"msg\":\"Copy to " + filepath.Join(stage, "dest.txt") + "\"}\n" + end,
		runStart + "{\"type\":\"MSG\",\"rule_nr\":0,\"path\":\"a.txt\",\"sender\":\"copy\",\"msg\":\"Copied somewhere\"}\n" + end,
		runStart + "{\"type\":\"MSG\",\"rule_nr\":0,\"path\":\"a.txt\",\"sender\":\"copy\",\"msg\":\"Copy to /tmp/outside.txt\"}\n" + end,
	} {
		if _, ok := report(badStage, false, stage, rules, reportText{conflict: "conflict", invalid: "invalid"}); ok {
			t.Errorf("accepted bad staged report %q", badStage)
		}
	}
	good := runStart +
		"{\"type\":\"MSG\",\"rule_nr\":0,\"path\":\"a.txt\",\"sender\":\"conflict\",\"msg\":\"exists\"}\n" +
		"{\"type\":\"MSG\",\"rule_nr\":0,\"path\":\"a.txt\",\"sender\":\"copy\",\"msg\":\"Copy to " + filepath.Join(stage, "dest.txt") + "\"}\n" +
		end
	r, ok := report(good, false, stage, rules, reportText{conflict: "conflict", invalid: "invalid"})
	if !ok || r.Count != 1 || r.ErrorCount != 0 || len(r.copies) != 1 || r.copies[0].rel != "dest.txt" || len(r.Lines) != 2 || len(r.Items) != 1 || r.Items[0].Message != "Copy to "+filepath.Join(stage, "dest.txt") {
		t.Fatalf("report = %+v (ok=%v)", r, ok)
	}
	partial := runStart +
		"{\"type\":\"MSG\",\"rule_nr\":0,\"level\":\"info\",\"path\":\"a.txt\",\"sender\":\"rename\",\"msg\":\"Renaming to new.txt\"}\n" +
		"{\"type\":\"MSG\",\"rule_nr\":1,\"level\":\"error\",\"path\":\"b.csv\",\"sender\":\"move\",\"msg\":\"File exists\"}\n" +
		`{"type":"REPORT","success_count":1,"error_count":1}`
	rules = []rule{{Actions: []map[string]string{{"rename": "new.txt"}}}, {Actions: []map[string]string{{"move": "out.csv"}}}}
	pr, ok := report(partial, false, "", rules, reportText{conflict: "conflict", invalid: "invalid"})
	if !ok || pr.Count != 1 || pr.ErrorCount != 1 || len(pr.Items) != 2 || pr.Items[0].Message != "Renaming to new.txt" || pr.Items[1].Err != "File exists" {
		t.Fatalf("partial report = %+v (ok=%v)", pr, ok)
	}
}

func TestConfigOutputs(t *testing.T) {
	for _, tc := range []struct {
		verb, text string
		count      int
	}{
		{"check", "No problems found in rules.yaml", 1},
		{"show", "rules:\n  - locations: [.]\n", 1},
		{"list", "┏━━┓\n┃ Config ┃\n┡━━┩\n│ 1 │ rules.yaml │\n│ 2 │ rules.yaml │\n└──┘", 1},
	} {
		if got, ok := decode(tc.verb, []byte(tc.text), []rule{{}}, "", reportText{conflict: "conflict", invalid: "invalid"}); !ok || got.Count != tc.count {
			t.Fatal(tc, got)
		}
		if _, ok := decode(tc.verb, []byte("truncated"), []rule{{}}, "", reportText{conflict: "conflict", invalid: "invalid"}); ok {
			t.Fatal(tc)
		}
	}
	noFooter := "┏━━━━━━━━┳━━━━━━┓\n┃ Config ┃ Path ┃\n┡━━━━━━━━╇━━━━━━┩\n│ alpha  │ /tmp/a.yaml │\n│ beta   │ /tmp/b.yaml │"
	if _, ok := decode("list", []byte(noFooter), nil, "", reportText{conflict: "conflict", invalid: "invalid"}); ok {
		t.Fatalf("accepted list table missing footer")
	}
}

func TestPublishPrivateCopyAndLimit(t *testing.T) {
	dir := t.TempDir()
	stage, err := os.MkdirTemp(dir, ".ncly-organize-")
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(stage, "report.txt")
	kept := filepath.Join(dir, "report.txt")
	if err := os.WriteFile(kept, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(source, 0o644); err != nil {
		t.Fatal(err)
	}
	lines := []string{"a.txt: Copy to " + source}
	items := []Item{{Path: "a.txt", Message: "Copy to " + source}}
	res := Result{Count: 1, Lines: lines, Items: items, copies: []stagedCopy{{rel: "report.txt"}}}
	res.publishCopies(stage, testPrinter(t))
	if res.Count != 1 || res.ErrorCount != 0 {
		t.Fatal(res)
	}
	target := filepath.Join(dir, "report 2.txt")
	if got, err := os.ReadFile(kept); err != nil || string(got) != "original" {
		t.Fatal(string(got), err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "new" {
		t.Fatal(string(got), err)
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o600 || lines[0] != "a.txt: Copy to "+target || items[0].Message != "Copy to "+target {
		t.Fatal(info, lines, items, err)
	}

	// Exhausting maxAttempts returns fs.ErrExist, and non-positive maxAttempts returns fs.ErrInvalid.
	stage2, err := os.MkdirTemp(dir, ".ncly-organize-")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage2, "report.txt"), []byte("third"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if n, err := publishCopy(root, filepath.Base(stage2), "report.txt", 2); n != "" || !errors.Is(err, fs.ErrExist) {
		t.Fatalf("exhaustion = (%q, %v), want (empty, fs.ErrExist)", n, err)
	}
	if n, err := publishCopy(root, filepath.Base(stage2), "report.txt", 0); n != "" || !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("zero limit = (%q, %v), want (empty, fs.ErrInvalid)", n, err)
	}
}

func TestMapErrorTable(t *testing.T) {
	registry, manifestBytes := loadRegistry(t)
	bundle, err := i18n.Load(i18n.Locales(), os.DirFS(filepath.Join("..", "locales")))
	if err != nil {
		t.Fatal(err)
	}
	call := provider.Call{Path: "organize check", Printer: bundle.Printer("en")}
	wantUsage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	matched := mapError(call, "check", wrap.Ended{Exit: 1, Stdout: []byte("Error: Config problem\n")})
	if got := verdict(registry, matched); got != wantUsage {
		t.Fatalf("matched verdict = %+v, want %+v", got, wantUsage)
	}
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'organize v3.4.0'; exit 0; fi\necho 'boom' >&2; exit 3\n"
	if err := os.WriteFile(filepath.Join(bin, "organize"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	wantRuntime := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	_, problem := Execute(t.Context(), provider.Call{Path: "organize list", Printer: bundle.Printer("en")}, manifestBytes, Request{Verb: "list"})
	if problem == nil {
		t.Fatalf("unmatched = nil, want %+v", wantRuntime)
	}
	if got := verdict(registry, *problem); got != wantRuntime {
		t.Fatalf("unmatched verdict = %+v, want %+v", got, wantRuntime)
	}
}

func TestActionChainReportsOneMatch(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":1,"sender":"rename","path":"a.txt","msg":"Renaming to temp.txt"}
{"type":"MSG","rule_nr":1,"sender":"move","path":"temp.txt","msg":"Move to out.bin"}
{"type":"REPORT","success_count":1,"error_count":0}`
	rules := []rule{
		{Actions: []map[string]string{{"rename": "unused.txt"}}},
		{Actions: []map[string]string{{"rename": "temp.txt"}, {"move": "out.bin"}}},
	}
	got, ok := report(events, false, "", rules, reportText{conflict: "conflict", invalid: "invalid"})
	if !ok || len(got.Lines) != 2 || len(got.Items) != 1 || got.Items[0] != (Item{Path: "a.txt", Message: "Move to out.bin"}) {
		t.Fatal(got)
	}
}

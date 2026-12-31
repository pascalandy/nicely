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
	const start = "{\"type\":\"START\",\"simulate\":true}\n"
	const end = `{"type":"REPORT","success_count":1,"error_count":0}`
	for _, bad := range []string{
		"", start, end, start + "{}", start + end + "\n{}",
		start + `{"type":"REPORT","error_count":1,"success_count":0}`,
		start + `{"type":"REPORT","error_count":0,"success_count":1,"fail":true}`,
		start + "{\"type\":\"MSG\",\"msg\":\"moving\"}\n" + end,
		start + "{\"type\":\"MSG\",\"path\":\"\",\"msg\":\"moving\"}\n" + end,
		start + "{\"type\":\"MSG\",\"path\":\"  \\t \",\"msg\":\"moving\"}\n" + end,
		start + "{\"type\":\"MSG\",\"path\":\"a.txt\"}\n" + end,
		start + "{\"type\":\"MSG\",\"path\":\"a.txt\",\"msg\":\"\"}\n" + end,
		start + "{\"type\":\"MSG\",\"path\":\"a.txt\",\"msg\":\" \\n \"}\n" + end,
	} {
		if _, ok := report(bad, true); ok {
			t.Errorf("accepted %q", bad)
		}
	}
	good := start +
		"{\"type\":\"MSG\",\"path\":\"a.txt\",\"sender\":\"conflict\",\"msg\":\"exists\"}\n" +
		"{\"type\":\"MSG\",\"path\":\"a.txt\",\"sender\":\"copy\",\"msg\":\"Copy to dest.txt\"}\n" +
		end
	r, ok := report(good, true)
	if !ok || r.Count != 1 || r.copyEvents != 1 || len(r.Lines) != 2 {
		t.Fatalf("report = %+v (ok=%v)", r, ok)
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
		if got, ok := decode(tc.verb, []byte(tc.text), 1); !ok || got.Count != tc.count {
			t.Fatal(tc, got)
		}
		if _, ok := decode(tc.verb, []byte("truncated"), 1); ok {
			t.Fatal(tc)
		}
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
	lines := []string{"Copy to " + source}
	published, err := publishCopies(stage, lines)
	if err != nil || published != 1 {
		t.Fatalf("publishCopies = (%d, %v), want (1, nil)", published, err)
	}
	target := filepath.Join(dir, "report 2.txt")
	if got, err := os.ReadFile(kept); err != nil || string(got) != "original" {
		t.Fatal(string(got), err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "new" {
		t.Fatal(string(got), err)
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o600 || lines[0] != "Copy to "+target {
		t.Fatal(info, lines, err)
	}

	// Exhausting maxAttempts returns fs.ErrExist, and non-positive maxAttempts returns fs.ErrInvalid.
	stage2, err := os.MkdirTemp(dir, ".ncly-organize-")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage2, "report.txt"), []byte("third"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := publishCopiesLimit(stage2, nil, 2); n != 0 || !errors.Is(err, fs.ErrExist) {
		t.Fatalf("exhaustion = (%d, %v), want (0, fs.ErrExist)", n, err)
	}
	if n, err := publishCopiesLimit(stage2, nil, 0); n != 0 || !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("zero limit = (%d, %v), want (0, fs.ErrInvalid)", n, err)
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

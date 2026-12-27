package client

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReport(t *testing.T) {
	const start = "{\"type\":\"START\",\"simulate\":true}\n"
	const end = `{"type":"REPORT","success_count":1,"error_count":0}`
	for _, bad := range []string{start, end, start + "{}", start + end + "\n{}", start + `{"type":"REPORT","error_count":1,"success_count":0}`, start + `{"type":"REPORT","error_count":0,"success_count":1,"fail":true}`} {
		if _, ok := report(bad, true); ok {
			t.Errorf("accepted %q", bad)
		}
	}
	if r, ok := report(start+end, true); !ok || r.Count != 1 {
		t.Fatal(r)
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

func TestPublishPrivateCopy(t *testing.T) {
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
	if err := publishCopies(stage, lines); err != nil {
		t.Fatal(err)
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
}

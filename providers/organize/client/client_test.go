package client

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
	"go.yaml.in/yaml/v3"
)

func TestReport(t *testing.T) {
	const start = "{\"type\":\"START\",\"simulate\":true}\n"
	const end = `{"type":"REPORT","success_count":1,"error_count":0}`
	for _, bad := range []string{
		"", start, end, start + "{}", start + end + "\n{}",
		start + `{"type":"REPORT","error_count":1,"success_count":0}`,
		start + `{"type":"REPORT","error_count":0,"success_count":1,"fail":true}`,
	} {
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

	// Exhausting maxAttempts returns fs.ErrExist, and non-positive maxAttempts returns fs.ErrInvalid.
	stage2, err := os.MkdirTemp(dir, ".ncly-organize-")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage2, "report.txt"), []byte("third"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := publishCopiesLimit(stage2, nil, 2); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("exhaustion err = %v, want fs.ErrExist", err)
	}
	if err := publishCopiesLimit(stage2, nil, 0); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("zero limit err = %v, want fs.ErrInvalid", err)
	}
}

func TestMapErrorTable(t *testing.T) {
	bundle, err := i18n.Load(i18n.Locales(), os.DirFS(filepath.Join("..", "locales")))
	if err != nil {
		t.Fatal(err)
	}
	call := provider.Call{Path: "organize check", Printer: bundle.Printer("en")}
	matched := mapError(call, "check", wrap.Ended{Exit: 1, Stdout: []byte("Error: Config problem\n")})
	if len(matched.Errors) != 1 || matched.Errors[0].Code != contract.UsageInvalid {
		t.Fatalf("matched = %+v, want USAGE_INVALID", matched)
	}
	if err := os.WriteFile(filepath.Join(t.TempDir(), "x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// Unmatched failure falls back to wrap.Ended.Failed() via Execute in real runs; verify unmatched branch here via Execute.
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'organize v3.4.0'; exit 0; fi\necho 'boom' >&2; exit 3\n"
	if err := os.WriteFile(filepath.Join(bin, "organize"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	manifestBytes, err := os.ReadFile(filepath.Join("..", "manifest.toml"))
	if err != nil {
		t.Fatal(err)
	}
	_, problem := Execute(t.Context(), provider.Call{Path: "organize list", Printer: bundle.Printer("en")}, manifestBytes, Request{Verb: "list"})
	if problem == nil || len(problem.Errors) != 1 || problem.Errors[0].Code != contract.Runtime {
		t.Fatalf("unmatched = %+v, want RUNTIME", problem)
	}
}

// TestOrganizeHelper acts as a portable fake organize binary for TestFullCopyUmask077.
func TestOrganizeHelper(t *testing.T) {
	mode := os.Getenv("ORGANIZE_COPY_HELPER")
	if mode == "" {
		return
	}
	idx := -1
	for i, arg := range os.Args {
		if arg == "--" {
			idx = i + 1
			break
		}
	}
	if idx < 0 || idx >= len(os.Args) {
		os.Exit(2)
	}
	args := os.Args[idx:]
	switch args[0] {
	case "--version":
		fmt.Println("organize v3.4.0")
	case "check":
		fmt.Println("No problems found in", args[1])
	case "run":
		workDir := args[4]
		cfgPath := args[len(args)-1]
		raw, err := os.ReadFile(cfgPath)
		if err != nil {
			os.Exit(3)
		}
		var cfg config
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			os.Exit(4)
		}
		dest := filepath.Join(workDir, cfg.Rules[0].Actions[0]["copy"])
		data, err := os.ReadFile(filepath.Join(workDir, "a.txt"))
		if err != nil {
			os.Exit(5)
		}
		if err := os.WriteFile(dest, data, 0o600); err != nil {
			os.Exit(6)
		}
		if err := os.Chmod(dest, 0o644); err != nil {
			os.Exit(7)
		}
		if mode == "fail" {
			os.Exit(1)
		}
		absDest, _ := filepath.Abs(dest)
		fmt.Println(`{"type":"START","simulate":false}`)
		fmt.Printf("{\"type\":\"MSG\",\"path\":\"a.txt\",\"msg\":\"Copy to %s\"}\n", absDest)
		fmt.Println(`{"type":"REPORT","success_count":1,"error_count":0}`)
	}
	os.Exit(0)
}

func TestFullCopyUmask077(t *testing.T) {
	manifestBytes, err := os.ReadFile(filepath.Join("..", "manifest.toml"))
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), os.DirFS(filepath.Join("..", "locales")))
	if err != nil {
		t.Fatal(err)
	}

	oldUmask := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(oldUmask) })

	dir := t.TempDir()
	t.Chdir(dir)
	inbox := filepath.Join(dir, "inbox")
	if err := os.Mkdir(inbox, 0o700); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(inbox, "a.txt")
	if err := os.WriteFile(src, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(src, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("copy.yaml", []byte("rules: [{locations: [.], actions: [{copy: dest.txt}]}]\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	shim := fmt.Sprintf("#!/bin/sh\nexec %q -test.run=^TestOrganizeHelper$ -- \"$@\"\n", exe)
	if err := os.WriteFile(filepath.Join(bin, "organize"), []byte(shim), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	call := provider.Call{
		Path:    "organize run",
		Args:    []string{"copy.yaml", "inbox"},
		Flags:   map[string]string{"force": "true"},
		Printer: bundle.Printer("en"),
		JSON:    true,
		Mode:    contract.NonInteractive,
	}

	// Failure path cleans up staging directory and publishes nothing.
	t.Setenv("ORGANIZE_COPY_HELPER", "fail")
	_, problem := Execute(t.Context(), call, manifestBytes, Request{Verb: "run", Config: "copy.yaml", Directory: "inbox"})
	if problem == nil || len(problem.Errors) != 1 || problem.Errors[0].Code != contract.Runtime {
		t.Fatalf("fail mode = %+v, want RUNTIME", problem)
	}
	if _, err := os.Stat(filepath.Join(inbox, "dest.txt")); !os.IsNotExist(err) {
		t.Fatalf("dest.txt exists after failed copy")
	}
	checkNoStage(t, inbox)

	// Success path publishes with 0600 permissions and cleans up staging directory.
	t.Setenv("ORGANIZE_COPY_HELPER", "ok")
	res, problem := Execute(t.Context(), call, manifestBytes, Request{Verb: "run", Config: "copy.yaml", Directory: "inbox"})
	if problem != nil || res.Count != 1 {
		t.Fatalf("ok mode = %+v, %+v", res, problem)
	}
	dest := filepath.Join(inbox, "dest.txt")
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("published copy perm = %04o, want 0600", info.Mode().Perm())
	}
	if got, err := os.ReadFile(dest); err != nil || string(got) != "secret" {
		t.Fatalf("published copy content = %q (%v)", string(got), err)
	}
	if len(res.Lines) != 1 || !strings.HasSuffix(res.Lines[0], dest) {
		t.Fatalf("lines = %v, want rewritten path %s", res.Lines, dest)
	}
	checkNoStage(t, inbox)
}

func checkNoStage(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".ncly-organize-") {
			t.Fatalf("staging dir leaked: %s", e.Name())
		}
	}
}

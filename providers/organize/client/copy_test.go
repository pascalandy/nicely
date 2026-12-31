package client

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"go.yaml.in/yaml/v3"
)

// TestOrganizeHelper acts as a portable fake organize binary for copy tests.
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
		copyDest := ""
		for _, r := range cfg.Rules {
			for _, a := range r.Actions {
				if d, ok := a["copy"]; ok {
					copyDest = filepath.Join(workDir, d)
				}
			}
		}
		absDest, _ := filepath.Abs(copyDest)
		writeAt := func(target string) {
			data, err := os.ReadFile(filepath.Join(workDir, "a.txt"))
			if err != nil {
				os.Exit(5)
			}
			if err := os.WriteFile(target, data, 0o600); err != nil {
				os.Exit(6)
			}
			if err := os.Chmod(target, 0o644); err != nil {
				os.Exit(7)
			}
		}
		switch mode {
		case "ok":
			writeAt(copyDest)
			fmt.Println(`{"type":"START","simulate":false}`)
			fmt.Printf("{\"type\":\"MSG\",\"path\":\"a.txt\",\"sender\":\"copy\",\"msg\":\"Copy to %s\"}\n", absDest)
			fmt.Println(`{"type":"REPORT","success_count":1,"error_count":0}`)
		case "fail":
			writeAt(copyDest)
			os.Exit(1)
		case "ghost-sender":
			fmt.Println(`{"type":"START","simulate":false}`)
			fmt.Printf("{\"type\":\"MSG\",\"path\":\"a.txt\",\"sender\":\"copy\",\"msg\":\"Copy to %s\"}\n", absDest)
			fmt.Println(`{"type":"REPORT","success_count":1,"error_count":0}`)
		case "ghost-nosender":
			fmt.Println(`{"type":"START","simulate":false}`)
			fmt.Printf("{\"type\":\"MSG\",\"path\":\"a.txt\",\"msg\":\"Copy to %s\"}\n", absDest)
			fmt.Println(`{"type":"REPORT","success_count":1,"error_count":0}`)
		case "zero-match":
			fmt.Println(`{"type":"START","simulate":false}`)
			fmt.Println(`{"type":"REPORT","success_count":0,"error_count":0}`)
		case "mixed-ghost":
			fmt.Println(`{"type":"START","simulate":false}`)
			fmt.Println(`{"type":"MSG","path":"b.csv","sender":"rename","msg":"Renaming to r.csv"}`)
			fmt.Printf("{\"type\":\"MSG\",\"path\":\"a.txt\",\"sender\":\"copy\",\"msg\":\"Copy to %s\"}\n", absDest)
			fmt.Println(`{"type":"REPORT","success_count":2,"error_count":0}`)
		case "mixed-nosender":
			fmt.Println(`{"type":"START","simulate":false}`)
			fmt.Printf("{\"type\":\"MSG\",\"path\":\"a.txt\",\"msg\":\"Copy to %s\"}\n", absDest)
			fmt.Println(`{"type":"REPORT","success_count":1,"error_count":0}`)
		case "mixed-extra":
			writeAt(copyDest)
			fmt.Println(`{"type":"START","simulate":false}`)
			fmt.Println(`{"type":"MSG","path":"b.csv","sender":"rename","msg":"Renaming to r.csv"}`)
			fmt.Println(`{"type":"REPORT","success_count":1,"error_count":0}`)
		case "mixed-ok":
			writeAt(copyDest)
			fmt.Println(`{"type":"START","simulate":false}`)
			fmt.Println(`{"type":"MSG","path":"b.csv","sender":"rename","msg":"Renaming to r.csv"}`)
			fmt.Printf("{\"type\":\"MSG\",\"path\":\"a.txt\",\"sender\":\"copy\",\"msg\":\"Copy to %s\"}\n", absDest)
			fmt.Println(`{"type":"REPORT","success_count":2,"error_count":0}`)
		case "wrong-dest":
			writeAt(filepath.Join(filepath.Dir(copyDest), "other.txt"))
			fmt.Println(`{"type":"START","simulate":false}`)
			fmt.Printf("{\"type\":\"MSG\",\"path\":\"a.txt\",\"sender\":\"copy\",\"msg\":\"Copy to %s\"}\n", absDest)
			fmt.Println(`{"type":"REPORT","success_count":1,"error_count":0}`)
		default:
			os.Exit(8)
		}
	}
	os.Exit(0)
}

func setupCopyHarness(t *testing.T, yamlBody string) (contract.Registry, []byte, provider.Call, string) {
	t.Helper()
	registry, manifestBytes := loadRegistry(t)
	bundle, err := i18n.Load(i18n.Locales(), os.DirFS(filepath.Join("..", "locales")))
	if err != nil {
		t.Fatal(err)
	}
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
	if err := os.WriteFile("copy.yaml", []byte(yamlBody), 0o600); err != nil {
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
	return registry, manifestBytes, call, inbox
}

func TestFullCopyUmask077(t *testing.T) {
	oldUmask := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(oldUmask) })

	registry, manifestBytes, call, inbox := setupCopyHarness(t, "rules: [{locations: [.], actions: [{copy: dest.txt}]}]\n")
	wantRuntime := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}

	// Failure path cleans up staging directory and publishes nothing.
	t.Setenv("ORGANIZE_COPY_HELPER", "fail")
	_, problem := Execute(t.Context(), call, manifestBytes, Request{Verb: "run", Config: "copy.yaml", Directory: "inbox"})
	if problem == nil {
		t.Fatalf("fail mode = nil, want %+v", wantRuntime)
	}
	if got := verdict(registry, *problem); got != wantRuntime {
		t.Fatalf("fail mode verdict = %+v, want %+v", got, wantRuntime)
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
	if len(res.Items) != 1 || !strings.HasSuffix(res.Items[0].Message, dest) || strings.Contains(res.Items[0].Message, ".ncly-organize-") {
		t.Fatalf("items = %+v, want rewritten path %s", res.Items, dest)
	}
	checkNoStage(t, inbox)
}

func TestCopyEffectVerification(t *testing.T) {
	const copyOnly = "rules: [{locations: [.], actions: [{copy: dest.txt}]}]\n"
	const copyResult = "rules: [{locations: [.], actions: [{copy: result.txt}]}]\n"
	const mixed = "rules:\n  - locations: [.]\n    filters: [{extension: csv}]\n    actions: [{rename: r.csv}]\n  - locations: [.]\n    filters: [{extension: txt}]\n    actions: [{copy: dest.txt}]\n"
	wantRuntime := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}

	for _, tc := range []struct {
		name, mode, cfg, dest string
		wantFail              bool
		wantCount             int
		wantDest              bool
	}{
		{"ghost-sender", "ghost-sender", copyOnly, "dest.txt", true, 0, false},
		{"ghost-nosender", "ghost-nosender", copyOnly, "dest.txt", true, 0, false},
		{"zero-match", "zero-match", copyOnly, "dest.txt", false, 0, false},
		{"mixed-ghost", "mixed-ghost", mixed, "dest.txt", true, 0, false},
		{"mixed-nosender", "mixed-nosender", mixed, "dest.txt", true, 0, false},
		{"mixed-extra", "mixed-extra", mixed, "dest.txt", true, 0, false},
		{"mixed-ok", "mixed-ok", mixed, "dest.txt", false, 2, true},
		{"wrong-dest", "wrong-dest", copyResult, "result.txt", true, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry, manifestBytes, call, inbox := setupCopyHarness(t, tc.cfg)
			t.Setenv("ORGANIZE_COPY_HELPER", tc.mode)
			res, problem := Execute(t.Context(), call, manifestBytes, Request{Verb: "run", Config: "copy.yaml", Directory: "inbox"})
			if tc.wantFail {
				if problem == nil {
					t.Fatalf("%s: got nil problem, want %+v", tc.name, wantRuntime)
				}
				if got := verdict(registry, *problem); got != wantRuntime {
					t.Fatalf("%s: verdict = %+v, want %+v", tc.name, got, wantRuntime)
				}
			} else {
				if problem != nil || res.Count != tc.wantCount {
					t.Fatalf("%s: got (%+v, %+v), want count %d", tc.name, res, problem, tc.wantCount)
				}
			}
			_, err := os.Stat(filepath.Join(inbox, tc.dest))
			if tc.wantDest && err != nil {
				t.Fatalf("%s: %s missing: %v", tc.name, tc.dest, err)
			}
			if !tc.wantDest && !os.IsNotExist(err) {
				t.Fatalf("%s: unexpected %s (err=%v)", tc.name, tc.dest, err)
			}
			if _, err := os.Stat(filepath.Join(inbox, "other.txt")); !os.IsNotExist(err) {
				t.Fatalf("%s: unexpected other.txt published (err=%v)", tc.name, err)
			}
			checkNoStage(t, inbox)
		})
	}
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

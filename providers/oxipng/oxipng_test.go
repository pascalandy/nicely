package oxipng

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/oxipng/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

type flags = map[string]string

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func newCall(t *testing.T, name string, f flags, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if f == nil {
		f = flags{}
	}
	return provider.Call{Path: "oxipng " + name, Args: args, Flags: f, JSON: true, Printer: bundle.Printer("en")}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields, contract.Outcome) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data, out
}

func put(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// folder makes the inputs of the tests and enters their folder.
func folder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	bad := tagged()
	bad[45] ^= 1
	for name, data := range map[string][]byte{
		"a.png": tagged(), "b.png": still(50), "-dash.png": tagged(), "my photo.png": tagged(), "anim.png": animated(), "kept.png": []byte("kept"),
		"invalid.dat": []byte("not a png\n"), "cut.dat": tagged()[:120], "checksum.dat": bad, "sub/c.PNG": still(70), "sub/note.txt": nil, "twin/a.png": still(5),
	} {
		put(t, name, data)
	}
	if err := os.Mkdir("empty", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.png", "link.png"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func usage(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestOptimize(t *testing.T) {
	log := tool(t, "work")
	folder(t)
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for _, input := range []string{"a.png", "-dash.png", "my photo.png"} {
		v, data, _ := run(t, newCall(t, "optimize", flags{"level": "4", "zopfli": "true", "iterations": "3"}, input, "-out.png"))
		if v.Exit != 0 || data["lossless"] != true || data["changed"] != true || data["metadata_count"] != 1 || data["width"] != 8 || shade(t, "-out.png") != 100 {
			t.Fatalf("%s: %+v %v", input, v, data)
		}
		info, err := os.Stat("-out.png")
		if err != nil || info.Mode().Perm() != 0o600 || info.Size() != data["bytes_after"] {
			t.Fatalf("%v %v", info, err)
		}
		if err := os.Remove("-out.png"); err != nil {
			t.Fatal(err)
		}
	}
	args, err := os.ReadFile(log)
	if err != nil || !strings.HasPrefix(string(args), "--json --opt 4 --max-raw-size 268435456 --zopfli --zi 3 --out /") {
		t.Errorf("got %s %v", args, err)
	}
	if v, data, _ := run(t, newCall(t, "optimize", flags{"force": "true"}, "a.png", "kept.png")); v.Exit != 0 || shade(t, "kept.png") != 100 {
		t.Errorf("got %+v %v", v, data)
	}
	if v, data, _ := run(t, newCall(t, "optimize", nil, "anim.png", "new.png")); v.Exit != 0 || data["frames"] != 2 || data["animated"] != true {
		t.Errorf("got %+v %v", v, data)
	}
}

func TestBatches(t *testing.T) {
	log := tool(t, "work")
	folder(t)
	recursive := flags{"recursive": "true", "output-dir": "empty", "suffix": "-min"}
	v, data, out := run(t, newCall(t, "export", recursive, "a.png", "sub/"))
	if v.Exit != 0 || data["files"] != 2 || len(out.Results) != 2 || shade(t, "empty/a-min.png") != 100 || shade(t, "empty/c-min.PNG") != 70 {
		t.Fatalf("export: %+v %v", v, data)
	}
	if args, _ := os.ReadFile(log); !strings.Contains(string(args), " --dir /") {
		t.Errorf("got %s", args)
	}
	v, data, _ = run(t, newCall(t, "replace", flags{"force": "true", "recursive": "true"}, "a.png", "sub"))
	if v.Exit != 0 || data["changed_files"] != 2 || shade(t, "sub/c.PNG") != 70 {
		t.Fatalf("replace: %+v %v", v, data)
	}
	before, err := os.Stat("a.png")
	if err != nil {
		t.Fatal(err)
	}
	v, data, _ = run(t, newCall(t, "replace", flags{"force": "true"}, "a.png"))
	after, err := os.Stat("a.png")
	if v.Exit != 0 || data["changed_files"] != 0 || err != nil || !os.SameFile(before, after) {
		t.Errorf("an optimized file changed: %+v %v %v", v, data, err)
	}
	v, data, _ = run(t, newCall(t, "estimate", nil, "b.png", "a.png"))
	if v.Exit != 0 || data["files"] != 2 || data["bytes_saved"].(int64) < 1 || shade(t, "b.png") != 50 {
		t.Errorf("estimate: %+v %v", v, data)
	}
}

// TestConflict changes one of two files while oxipng runs. The other file still gets its result.
func TestConflict(t *testing.T) {
	tool(t, "work")
	folder(t)
	t.Setenv("OXIPNG_TOUCH", "a.png")
	v, data, out := run(t, newCall(t, "replace", flags{"force": "true"}, "a.png", "b.png"))
	if v != (contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}) || data["files"] != 1 || len(out.Results) != 2 {
		t.Fatalf("got %+v %v", v, data)
	}
	if errs := out.Results[0].Errors; len(errs) != 1 || errs[0].Code != client.CodeOutputConflict || out.Results[1].Errors != nil {
		t.Errorf("got %+v", out.Results)
	}
	if text, _ := os.ReadFile("a.png"); string(text) != "another program" {
		t.Errorf("the file of the other program is gone: %q", text)
	}
	put(t, "old.png", still(1))
	t.Setenv("OXIPNG_TOUCH", "old.png")
	if v, _, _ := run(t, newCall(t, "optimize", flags{"force": "true"}, "b.png", "old.png")); v != (contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}) {
		t.Errorf("got %+v", v)
	}
	t.Setenv("OXIPNG_TOUCH", "late.png")
	if v, _, _ := run(t, newCall(t, "optimize", nil, "b.png", "late.png")); v != usage(contract.ConfirmationRequired) {
		t.Errorf("got %+v", v)
	}
}

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		signal os.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		marker := tool(t, "wait")
		dir := folder(t)
		call := newCall(t, "replace", flags{"force": "true"}, "a.png", "b.png")
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return batch(ctx, call)
		})
	}
}

func TestHumanText(t *testing.T) {
	tool(t, "work")
	folder(t)
	for _, tc := range []struct {
		verb  string
		flags flags
		args  []string
		want  string
	}{
		{"optimize", flags{"dry-run": "true"}, []string{"a.png", "new.png"}, "Would write \"new.png\": "},
		{"optimize", nil, []string{"a.png", "new.png"}, "\"new.png\": "},
		{"replace", flags{"force": "true"}, []string{"new.png"}, "\"new.png\": already optimized, left unchanged"},
		{"estimate", nil, []string{"a.png"}, "\"a.png\": "},
	} {
		var text bytes.Buffer
		call := newCall(t, tc.verb, tc.flags, tc.args...)
		call.JSON, call.Stdout = false, &text
		if v, _, _ := run(t, call); v.Exit != 0 || !strings.HasPrefix(text.String(), tc.want) {
			t.Errorf("%s: got %+v %q", tc.verb, v, text.String())
		}
	}
}

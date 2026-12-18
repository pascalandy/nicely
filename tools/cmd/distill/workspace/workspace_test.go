package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentBuildsAndCleanup(t *testing.T) {
	parent, source, regular := testutil.TempDir(t), t.TempDir(), t.TempDir()
	user := filepath.Join(regular, "ncly-example")
	must(t, os.WriteFile(user, []byte("regular"), 0o700))
	userCore := filepath.Join(regular, "ncly")
	must(t, os.WriteFile(userCore, []byte("usual core"), 0o700))
	t.Setenv("PATH", regular+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_BIN_HOME", regular)
	must(t, os.WriteFile(filepath.Join(source, "go.mod"), []byte("module example.com/fixture\n\ngo 1.27.0\nrequire example.com/dep v1.0.0\n"), 0o600))
	dep := filepath.Join(source, "vendor", "example.com", "dep")
	must(t, os.MkdirAll(dep, 0o700))
	must(t, os.WriteFile(filepath.Join(source, "vendor", "modules.txt"), []byte("# example.com/dep v1.0.0\n## explicit; go 1.27.0\nexample.com/dep\n"), 0o600))
	must(t, os.WriteFile(filepath.Join(dep, "dep.go"), []byte("package dep\nfunc Show(s string){ print(s) }\n"), 0o600))
	root, err := exec.CommandContext(t.Context(), "go", "env", "GOROOT").Output()
	must(t, err)
	goPath := filepath.Join(strings.TrimSpace(string(root)), "bin", "go")
	a, err := Create(parent, "attempt-a")
	must(t, err)
	b, err := Create(parent, "attempt-a-sibling")
	must(t, err)
	must(t, os.Symlink(user, filepath.Join(a.Dir(), "build.json")))
	const name = "ncly-example"
	core := filepath.Join(a.Dir(), "core", "ncly")
	const script = "#!/bin/sh\necho \"$0\"\n"
	must(t, os.WriteFile(core, []byte(script), 0o700))
	assertCore := func() {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", `ncly && command -v ncly-example && echo "$XDG_BIN_HOME"`)
		cmd.Dir, cmd.Env = a.Target(), a.Environment()
		out, err := cmd.CombinedOutput()
		if err != nil || string(out) != core+"\n"+filepath.Join(a.Dir(), "bin", name)+"\n"+filepath.Dir(core)+"\n" {
			t.Fatalf("attempt's ncly and provider unavailable: %q, %v", out, err)
		}
	}
	var rebuild Build
	results := make(chan error, 2)
	for w, version := range map[*Workspace]string{a: "one", b: "two"} {
		dir := filepath.Join(source, version)
		must(t, os.Mkdir(dir, 0o700))
		program := "package main\nimport \"example.com/dep\"\nfunc main() { dep.Show(\"" + version + "\") }\n"
		must(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte(program), 0o600))
		spec := Build{
			Go: goPath, Source: source, Package: "./" + version, Name: name, Revision: version,
			Sidecars: map[string][]byte{name + ".toml": []byte(version), name + ".locales/en.toml": []byte("en"), name + ".skill/SKILL.md": []byte("skill")},
		}
		if w == a {
			rebuild = spec
		}
		go func() { results <- w.Build(t.Context(), spec) }()
	}
	for range 2 {
		must(t, <-results)
	}
	assertCore()
	initial, err := a.Verified()
	must(t, err)
	must(t, a.Build(t.Context(), rebuild))
	assertCore()
	first, err := a.Verified()
	must(t, err)
	if first.Core != core || first.CoreSHA256 == "" || first.CoreSHA256 != initial.CoreSHA256 {
		t.Fatal("provider rebuild changed the attempt core")
	}
	must(t, os.WriteFile(core, []byte("different core"), 0o700))
	if _, err := a.Command(t.Context()); err == nil {
		t.Fatal("accepted replaced core")
	}
	must(t, os.WriteFile(core, []byte(script), 0o700))
	second, err := b.Verified()
	must(t, err)
	if first.Attempt != "attempt-a" || first.Executable == second.Executable || first.SHA256 == second.SHA256 || len(first.Sidecars) != 3 {
		t.Fatalf("expected distinct builds with sidecars: %+v %+v", first, second)
	}
	a, err = Open(a.Dir(), "attempt-a")
	must(t, err)
	for w, version := range map[*Workspace]string{a: "one", b: "two"} {
		cmd, err := w.Command(t.Context())
		must(t, err)
		out, err := cmd.CombinedOutput()
		must(t, err)
		if string(out) != version || cmd.Dir != w.Target() {
			t.Fatalf("job used %q at %s", out, cmd.Dir)
		}
	}
	for _, path := range []string{name, name + ".toml"} {
		left, right := filepath.Join(a.Dir(), "bin", path), filepath.Join(b.Dir(), "bin", path)
		saved := left + ".save"
		must(t, os.Rename(left, saved))
		must(t, os.Rename(right, left))
		must(t, os.Rename(saved, right))
		for _, w := range []*Workspace{a, b} {
			if _, err := w.Command(t.Context()); err == nil {
				t.Fatalf("accepted exchanged %s", path)
			}
		}
		must(t, os.Rename(left, saved))
		must(t, os.Rename(right, left))
		must(t, os.Rename(saved, right))
	}
	must(t, os.RemoveAll(a.Target()))
	if _, err := Open(a.Dir(), "attempt-a"); err == nil {
		t.Fatal("resumed work after partial cleanup")
	}
	must(t, ResumeCleanup(a.Dir(), "attempt-a"))
	must(t, a.Cleanup())
	_, err = b.Command(t.Context())
	must(t, err)
	bad := Build{Go: goPath, Source: source, Package: "./absent", Name: name, Revision: "bad", Sidecars: map[string][]byte{name + ".toml": []byte("bad")}}
	if err := b.Build(t.Context(), bad); err == nil {
		t.Fatal("built missing package")
	}
	if _, err := b.Command(t.Context()); err == nil {
		t.Fatal("failed rebuild kept a stale receipt")
	}
	must(t, b.Cleanup())
	after, err := os.ReadFile(user)
	must(t, err)
	if string(after) != "regular" {
		t.Fatal("regular installation changed")
	}
	coreAfter, err := os.ReadFile(userCore)
	must(t, err)
	if string(coreAfter) != "usual core" {
		t.Fatal("regular core changed")
	}
}

func TestOwnershipAndEnvironment(t *testing.T) {
	parent := testutil.TempDir(t)
	t.Setenv("NCLY_CONFIG", "unowned")
	t.Setenv("TOKEN", "sentinel")
	w, err := Create(parent, "a")
	must(t, err)
	if _, err := Create(parent, "a"); err == nil {
		t.Fatal("adopted existing workspace")
	}
	if _, err := Open(w.Dir(), "b"); err == nil {
		t.Fatal("accepted another identity")
	}
	if _, err := Create(parent, "../escape"); err == nil {
		t.Fatal("accepted escaping id")
	}
	env := strings.Join(w.Environment(), "\n")
	for _, name := range []string{"HOME", "TMPDIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_BIN_HOME", "PATH"} {
		if !strings.Contains(env, name+"="+w.Dir()+string(filepath.Separator)) {
			t.Fatalf("unowned %s", name)
		}
	}
	if strings.Contains(env, "TOKEN=") || strings.Contains(env, "NCLY_CONFIG=") {
		t.Fatal("caller state retained")
	}
	outside := t.TempDir()
	core := filepath.Join(w.Dir(), "core")
	must(t, os.Rename(core, core+"-saved"))
	must(t, os.Symlink(outside, core))
	if err := w.Cleanup(); err == nil {
		t.Fatal("accepted redirected core")
	}
	must(t, os.Remove(core))
	must(t, os.Rename(core+"-saved", core))
	must(t, os.RemoveAll(w.Target()))
	must(t, os.Symlink(outside, w.Target()))
	if _, err := Open(w.Dir(), "a"); err == nil {
		t.Fatal("opened a redirected target")
	}
	if err := w.Cleanup(); err == nil {
		t.Fatal("accepted redirected cleanup target")
	}
	must(t, os.Rename(w.Dir(), w.Dir()+"-old"))
	replacement, err := Create(parent, "a")
	must(t, err)
	if err := w.Cleanup(); err == nil {
		t.Fatal("removed replacement attempt")
	}
	must(t, replacement.Cleanup())
}

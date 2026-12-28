package main

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadInputs(t *testing.T) {
	root := t.TempDir()
	tracked := map[string]bool{"a/own": true, "b/file name": true, "c/stat": true, "d/other": true}
	text := "# test log\nopen own\ngetenv HOME\nopen ../b/file name\nchdir ../c\nstat stat\nopen untracked\nopen " + filepath.Join(root, "d/other") + "\n"
	got, err := readInputs(strings.NewReader(text), root, "a", tracked)
	if err != nil || !maps.Equal(got, map[string]bool{"b/file name": true, "c/stat": true, "d/other": true}) {
		t.Fatal(got, err)
	}
	for _, s := range []string{"", "bad\nopen own", "# test log\nopen", "# test log\nstat ", "# test log\nother name"} {
		if _, err := readInputs(strings.NewReader(s), root, "a", tracked); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestVerifyReaders(t *testing.T) {
	readers := map[string][]string{"full": {"one"}, "first": {"one", "two"}, "second": {"two"}}
	choose := func(c changes, full bool) (plan, error) {
		if full || len(c.Paths) != 1 {
			t.Fatal(c, full)
		}
		if c.Paths[0] == "full" {
			return plan{Tier: "full"}, nil
		}
		return plan{Tier: "affected", Targets: []target{{Dir: "two"}}}, nil
	}
	if err := verifyReaders(readers, choose); err == nil || err.Error() != "first skips reader one" {
		t.Fatal(err)
	}
	readers["first"] = []string{"two"}
	if err := verifyReaders(readers, choose); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("discovery")
	if err := verifyReaders(readers, func(changes, bool) (plan, error) { return plan{}, failure }); !errors.Is(err, failure) {
		t.Fatal(err)
	}
}

func TestAuditReaders(t *testing.T) {
	root := fixture(t)
	logs := t.TempDir()
	if err := auditReaders(t.Context(), root, logs); err == nil {
		t.Fatal("accepted missing logs")
	}
	put(t, logs, "tools/cmd/read/test.log", "# test log\nopen ../../../providers/qpdf/warnings.go\n")
	if err := auditReaders(t.Context(), root, logs); err == nil || !strings.Contains(err.Error(), "skips reader tools/cmd/read") {
		t.Fatal(err)
	}
	// go list names the physical folder, so a linked checkout must find the same packages.
	link := filepath.Join(t.TempDir(), "checkout")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	if err := auditReaders(t.Context(), link, logs); err == nil || !strings.Contains(err.Error(), "skips reader tools/cmd/read") {
		t.Fatalf("through a link: %v", err)
	}
	put(t, logs, "tools/cmd/read/test.log", "# test log\nopen ../../../go.mod\n")
	if err := auditReaders(t.Context(), root, logs); err != nil {
		t.Fatal(err)
	}
}

func TestExternalReaders(t *testing.T) {
	root := fixture(t)
	const finish = "tools/cmd/distill/finish"
	const migration = "tools/cmd/distill/migration"
	const docs = "tools/cmd/plan"
	for _, dir := range []string{finish, migration, docs, "tools/cmd/distill"} {
		put(t, root, dir+"/read_test.go", "package main\nimport \"testing\"\nfunc TestRead(t *testing.T){}\n")
	}
	put(t, root, "providers/qpdf/change_test.go", "package qpdf\n")
	put(t, root, "providers/qpdf/client/read_test.go", "package client\n")
	put(t, root, "sdk/i18n/catalog.go", "package i18n\n")
	choose := newPlanner(t.Context(), root)
	for name, want := range map[string][]string{
		"providers/qpdf/manifest.toml":      {"providers/qpdf/client"},
		"providers/qpdf/testdata/image.jpg": {"providers/qpdf/client"},
		"providers/qpdf/warnings.go":        {finish, docs, "tools/cmd/distill"},
		"providers/qpdf/change_test.go":     {migration, docs},
		"providers/qpdf/selection.toml":     {finish},
		"providers/qpdf/progress.toml":      {docs},
		"tools/cmd/distill/read_test.go":    {docs},
		"docs/reference/providers.md":       {"providers/skill"},
	} {
		p, err := choose(changes{Paths: []string{name}}, false)
		if err != nil {
			t.Fatal(err)
		}
		// Production Go also selects the distillation tests, which need the full setup.
		if name == "providers/qpdf/change_test.go" && p.Integration {
			t.Errorf("%s selected integration for offline readers", name)
		}
		for _, dir := range want {
			if p.Tier != "affected" || !hasTarget(p, dir) {
				t.Errorf("%s missed %s: %+v", name, dir, p)
			}
		}
	}
}

func TestAuditReaderInputs(t *testing.T) {
	root := fixture(t)
	logs := t.TempDir()
	put(t, logs, "tools/cmd/read/wrong.log", "# test log\n")
	if err := auditReaders(t.Context(), root, logs); err == nil || !strings.Contains(err.Error(), "unexpected test log") {
		t.Fatal(err)
	}
	testGit(t, root, "read-tree", "--empty")
	if err := auditReaders(t.Context(), root, logs); err == nil || !strings.Contains(err.Error(), "no tracked inputs") {
		t.Fatal(err)
	}
}

func TestReaderCheckoutPath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "reader's checkout")
	for _, script := range []string{"scripts/test.sh", "scripts/test-reader.sh"} {
		data, err := os.ReadFile("../../../" + script)
		if err != nil {
			t.Fatal(err)
		}
		put(t, root, script, string(data))
	}
	testGit(t, root, "init", "-q")
	put(t, root, "go.mod", "module example.com/probe\n\ngo 1.27.0\n")
	put(t, root, "sdk/providertest/probe_test.go", "package probe\nimport \"testing\"\nfunc TestProbe(t *testing.T){}\n")
	put(t, root, "tools/go.mod", "module github.com/pascalandy/nicely/tools\n\ngo 1.27.0\n\ntool github.com/pascalandy/nicely/tools/cmd/check\n")
	put(t, root, "tools/cmd/check/main.go", `package main
import ("fmt";"os";"path/filepath")
func main(){
 if _,err:=os.Stat(filepath.Join(os.Args[3],"sdk/providertest/test.log"));err!=nil{panic(err)}
 fmt.Println("probe log present")
}`)
	t.Setenv("NCLY_AUDIT_READERS", "1")
	cmd := exec.CommandContext(t.Context(), "bash", "scripts/test.sh", "kit")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "probe log present") {
		t.Fatalf("%v: %s", err, out)
	}
}

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestReverseProductionAndTestImports(t *testing.T) {
	root := fixture(t)
	imports := map[string]string{
		"providers/consumer/use.go":       "package consumer\nimport \"example.com/check-fixture/providers/leaf\"\nconst Value = leaf.Value\n",
		"providers/testonly/base.go":      "package testonly\n",
		"providers/testonly/use_test.go":  "package testonly\nimport (\"testing\"; \"example.com/check-fixture/providers/consumer\")\nfunc TestValue(t *testing.T) { if consumer.Value != 1 { t.Fatal(consumer.Value) } }\n",
		"providers/external/base.go":      "package external\n",
		"providers/external/use_test.go":  "package external_test\nimport (\"testing\"; \"example.com/check-fixture/providers/testonly\")\nvar _ = testing.Short\nvar _ = testonly.Value\n",
		"providers/testonly/value.go":     "package testonly\nconst Value = 1\n",
		"providers/leaf/cmd/leaf/main.go": "package main\nimport \"example.com/check-fixture/providers/leaf\"\nfunc main() { _ = leaf.Value }\n",
		"tools/cmd/read/read_test.go":     "package main\nimport (\"testing\"; \"example.com/check-fixture/providers/leaf\")\nfunc TestValue(t *testing.T) { if leaf.Value != 1 { t.Fatal(leaf.Value) } }\n",
	}
	for name, data := range imports {
		put(t, root, name, data)
	}
	// Commit consumers before the base. Only the leaf changes in the measured diff.
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "consumers")
	testGit(t, root, "tag", "-f", "base")
	put(t, root, "providers/leaf/leaf.go", "package leaf\nconst Value = 2\n")
	p := planned(t, root)
	if p.Tier != "affected" {
		t.Fatalf("unexpected fallback: %+v", p)
	}
	for _, name := range []string{"leaf", "consumer", "testonly", "external", "leaf/cmd/leaf"} {
		if !selected(p, "example.com/check-fixture/providers/"+name) {
			t.Errorf("missing reverse consumer %s: %+v", name, p.Targets)
		}
	}
	if selected(p, "example.com/check-fixture/providers/other") {
		t.Fatal("unrelated package selected")
	}
	if !slices.ContainsFunc(p.Targets, func(target target) bool { return target.Module == "tools" && target.Fresh }) {
		t.Fatal("test-import consumer in tools must execute uncached")
	}
}

func TestGitWorkspaceUnion(t *testing.T) {
	root := fixture(t)
	put(t, root, "providers/leaf/committed.go", "package leaf\nconst Committed = 1\n")
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "change")
	testGit(t, root, "mv", "providers/leaf/spare.go", "providers/leaf/renamed.go")
	put(t, root, "providers/leaf/staged.go", "package leaf\nconst Staged = 1\n")
	testGit(t, root, "add", "providers/leaf/staged.go")
	put(t, root, "providers/leaf/leaf.go", "package leaf\nconst Value = 2\n")
	put(t, root, "providers/leaf/untracked.go", "package leaf\nconst Untracked = 1\n")
	p := planned(t, root)
	for _, name := range []string{"committed.go", "spare.go", "renamed.go", "staged.go", "leaf.go", "untracked.go"} {
		if !slices.Contains(p.Paths, "providers/leaf/"+name) {
			t.Errorf("Git input missing %s: %q", name, p.Paths)
		}
	}
	if p.Tier != "affected" || !selected(p, "example.com/check-fixture/providers/leaf") {
		t.Fatalf("existing package deletion and rename lost ownership: %+v", p)
	}
	if !slices.ContainsFunc(p.Targets, func(target target) bool {
		return target.Module == "tools" && target.Fresh && target.TestsOnly
	}) {
		t.Fatal("renamed Go link targets lost documentation readers")
	}
}

func TestOwnershipAndModuleBoundaries(t *testing.T) {
	cases := []struct {
		name, path, data, tier, failure string
	}{
		{"root fixtures", "testdata/providers/sample/sample.go", "package sample\nconst Value = 5\n", "affected", ""},
		{"tools", "tools/cmd/read/main.go", "package main\nfunc main() { println(1) }\n", "affected", ""},
		{"standalone", "testdata/providers/standalone/fixture.go", "package standalone\nconst Value = 2\n", "affected", ""},
		{"named standalone", "testdata/providers/standalone-named/fixture.go", "package standalone\nconst Value = 2\n", "affected", ""},
		{"unknown package", "unowned/testdata/input.go", "package input\n", "full", ""},
		{"external input", "providers/leaf/testdata/input.txt", "changed\n", "full", ""},
		{"docs data", "docs/data.json", "{}\n", "full", ""},
		{"plan script", "plan/script.sh", "exit 0\n", "full", ""},
		{"embedded skill", "providers/skill/nicely/SKILL.md", "changed\n", "affected", ""},
		{"template", "template/spec.md.jinja", "changed\n", "full", ""},
		{"manifest", "providers/leaf/manifest.toml", "changed\n", "full", ""},
		{"workflow", ".github/workflows/check.yml", "changed\n", "full", ""},
		{"checker", "tools/cmd/check/new.go", "package main\n", "full", ""},
		{"module", "go.mod", "module example.com/check-fixture\n\ngo 1.27.1\n", "full", ""},
		{"standalone spec", "testdata/providers/standalone/spec.md", "changed\n", "full", ""},
		{"unknown provider doc", "providers/leaf/README.md", "changed\n", "full", ""},
		{"nested provider spec", "providers/leaf/spec/nested/input.md", "changed\n", "full", ""},
		{"new module", "new/go.mod", "module example.com/new\n\ngo 1.27.0\n", "", "lacks full-tier coverage"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t)
			put(t, root, tc.path, tc.data)
			if tc.failure != "" {
				r := invoke(t, root, "--plan")
				if r.err == nil || !strings.Contains(r.stderr, tc.failure) {
					t.Fatalf("uncovered input passed: %+v", r)
				}
				return
			}
			p := planned(t, root)
			if p.Tier != tc.tier || (tc.tier == "affected" && len(p.Targets) == 0) {
				t.Fatalf("unexpected selection: %+v", p)
			}
			if tc.name == "tools" || strings.Contains(tc.name, "standalone") {
				for _, target := range p.Targets {
					if target.Module != "." && !target.Fresh {
						t.Fatal("external-input module lost uncached execution")
					}
				}
			}
		})
	}
}

func TestDeletedLastFileAndUnusualNames(t *testing.T) {
	root := fixture(t)
	if err := os.Remove(repositoryPath(root, "providers/other/other.go")); err != nil {
		t.Fatal(err)
	}
	name := "new folder/line\nname.txt"
	put(t, root, name, "package odd\n")
	p := planned(t, root)
	if p.Tier != "full" || !slices.Contains(p.Paths, name) || !slices.Contains(p.Paths, "providers/other/other.go") {
		t.Fatalf("deleted ownership or NUL-safe path lost: %+v", p)
	}
	// Removing the unknown name still requires full because the deleted package has no current metadata.
	if err := os.RemoveAll(filepath.Join(root, "new folder")); err != nil {
		t.Fatal(err)
	}
	if p = planned(t, root); p.Tier != "full" {
		t.Fatalf("deleted package passed affected selection: %+v", p)
	}
}

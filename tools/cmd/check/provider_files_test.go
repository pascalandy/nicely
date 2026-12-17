package main

import (
	"strings"
	"testing"
)

// A new provider changes its own files, the tool graph and the guide. None is Go code.
func TestProviderFilesStayAffected(t *testing.T) {
	root := fixture(t)
	put(t, root, "tools/cmd/distill/main.go", "package main\nfunc main() {}\n")
	put(t, root, "providers/scripted/scripted.go", "package scripted\nconst Value = 1\n")
	put(t, root, "providers/scripted/testdata/script/run.txtar", "exec true\n")
	put(t, root, "providers/records/intake.toml", "before\n")
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "owners")
	testGit(t, root, "tag", "-f", "base")
	static := []string{"manifest.toml", "intake.toml", "live.json", "locales/en.toml", "skill/SKILL.md", "sources/help.txt", "testdata/case.txt"}
	for _, name := range static {
		put(t, root, "providers/leaf/"+name, "changed\n")
	}
	put(t, root, "docs/tool-graph/graph.toml", "changed\n")
	put(t, root, "skills/use-nicely/SKILL.md", "changed\n")
	p := planned(t, root)
	if p.Tier != "affected" {
		t.Fatalf("a new provider selected the full tier: %+v", p.Reasons)
	}
	for _, dir := range []string{"providers/leaf", "tools/cmd/distill", "tools/cmd/toolgraph", "tools/cmd/plan"} {
		if !hasTarget(p, dir) {
			t.Errorf("missing owner %s: %+v", dir, p.Targets)
		}
	}
	for _, dir := range []string{"providers/other", "cmd/ncly", "internal/cli"} {
		if hasTarget(p, dir) {
			t.Errorf("selected the unrelated package %s", dir)
		}
	}
	// The scenarios of a provider run in the core tests, so its files select every Go package.
	for _, name := range []string{"manifest.toml", "testdata/script/new.txtar"} {
		testGit(t, root, "checkout", "-q", "--", ".")
		testGit(t, root, "clean", "-qfd")
		put(t, root, "providers/scripted/"+name, "changed\n")
		if p := planned(t, root); p.Tier != "affected" || !hasTarget(p, "cmd/ncly") || !hasTarget(p, "providers/other") {
			t.Fatalf("%s of a provider with scenarios skipped the core tests: %+v", name, p)
		}
	}
	testGit(t, root, "checkout", "-q", "--", ".")
	testGit(t, root, "clean", "-qfd")
	// Any other file of a provider, the files of the skill package and files without a Go package stay external.
	for _, name := range []string{"providers/leaf/justfile", "providers/leaf/other/en.toml", "providers/leaf/manifest.toml/x", "providers/skill/skill/SKILL.md", "providers/skill/manifest.toml", "providers/skill/testdata/case.txt", "providers/records/intake.toml", "providers/records/testdata/case.txt", "providers/leaf/testdata", "docs/tool-graph/other.toml", "skills/other/SKILL.md"} {
		put(t, root, name, "changed\n")
		p := planned(t, root)
		if p.Tier != "full" {
			t.Errorf("%s stayed in the affected tier: %+v", name, p.Reasons)
		}
		testGit(t, root, "checkout", "-q", "--", ".")
		testGit(t, root, "clean", "-qfd")
	}
}

func hasTarget(p plan, dir string) bool {
	for _, target := range p.Targets {
		if target.Dir == dir || strings.HasSuffix(target.Package, "/"+dir) {
			return true
		}
	}
	return false
}

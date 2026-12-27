package main

import (
	"slices"
	"strings"
	"testing"
)

// A new provider changes its own files, the tool graph and the guide. None is Go code.
// Each path is changed alone, so no path hides a missing owner of another.
func TestProviderFilesStayAffected(t *testing.T) {
	root := fixture(t)
	put(t, root, "sdk/i18n/rules.go", "package i18n\nconst Value = 1\n")
	put(t, root, "tools/cmd/distill/main.go", "package main\nfunc main() {}\n")
	put(t, root, "providers/leaf/client/client.go", "package client\nconst Value = 1\n")
	put(t, root, "providers/scripted/scripted.go", "package scripted\nconst Value = 1\n")
	put(t, root, "providers/scripted/testdata/script/run.txtar", "exec true\n")
	put(t, root, "providers/records/intake.toml", "before\n")
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "owners")
	testGit(t, root, "tag", "-f", "base")
	reset := func() {
		t.Helper()
		testGit(t, root, "checkout", "-q", "--", ".")
		testGit(t, root, "clean", "-qfd")
	}
	change := func(name string) plan {
		t.Helper()
		reset()
		put(t, root, name, "changed\n")
		return planned(t, root)
	}
	tools := []string{"tools/cmd/distill", "tools/cmd/plan", "tools/cmd/toolgraph", "tools/cmd/read"}
	// The readers of a provider file: its package, the catalog rules, and every tools test.
	leaf := append([]string{"providers/leaf", "sdk/i18n"}, tools...)
	client := append([]string{"providers/leaf/client", "sdk/i18n"}, tools...)
	owned := map[string][]string{
		"providers/leaf/manifest.toml":             leaf,
		"providers/leaf/intake.toml":               leaf,
		"providers/leaf/live.json":                 leaf,
		"providers/leaf/locales/en.toml":           leaf,
		"providers/leaf/skill/SKILL.md":            leaf,
		"providers/leaf/sources/help.txt":          leaf,
		"providers/leaf/sources/manual.md":         leaf,
		"providers/leaf/testdata/case.txt":         leaf,
		"providers/leaf/client/testdata/case.exit": client,
		"docs/tool-graph/graph.toml":               tools,
		"skills/use-nicely/references/pdf.md":      tools,
		"skills/use-nicely/SKILL.md":               tools,
	}
	for name, want := range owned {
		p := change(name)
		var got []string
		for _, target := range p.Targets {
			got = append(got, target.Dir)
		}
		slices.Sort(got)
		slices.Sort(want)
		if p.Tier != "affected" || !slices.Equal(got, want) {
			t.Errorf("%s: tier %s, targets %v, want %v", name, p.Tier, got, want)
		}
	}
	// A changed guard also needs the test that decides whether it still counts.
	const guard = "providers/leaf/writer_guard_test.go"
	reset()
	put(t, root, guard, "package leaf\n")
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "guard")
	testGit(t, root, "tag", "-f", "base")
	put(t, root, guard, "package leaf\n\nconst changed = 1\n")
	if p := planned(t, root); p.Tier != "affected" || !slices.ContainsFunc(p.Targets, func(g target) bool { return g.Dir == "tools/cmd/plan" }) {
		t.Errorf("%s: tier %s, targets %+v, want tools/cmd/plan", guard, p.Tier, p.Targets)
	}
	// The scenarios of a provider run in the core tests, so its files select every Go package.
	for _, name := range []string{"manifest.toml", "testdata/script/new.txtar"} {
		if p := change("providers/scripted/" + name); p.Tier != "affected" || !hasTarget(p, "cmd/ncly") || !hasTarget(p, "providers/other") {
			t.Errorf("%s of a provider with scenarios skipped the core tests: %+v", name, p)
		}
	}
	// The bundled skill and the core scenarios have readers in many packages, so they select every one too.
	for _, name := range []string{"providers/skill/skill/SKILL.md", "providers/skill/manifest.toml", "testdata/script/new.txtar"} {
		if p := change(name); p.Tier != "affected" || !hasTarget(p, "cmd/ncly") || !hasTarget(p, "providers/other") || !hasTarget(p, "tools/cmd/plan") {
			t.Errorf("%s skipped a reader: %+v", name, p)
		}
	}
	// Any other file of a provider, other files of the skill package and files without a Go package stay external.
	external := []string{
		"skills/use-nicely/.gitattributes", "skills/use-nicely/scripts/run.sh", "skills/use-nicely/extra.md",
		"skills/use-nicely/references/.gitattributes", "skills/use-nicely/references/sub/pdf.md",
		".gitattributes", "providers/.gitattributes", "providers/leaf/.gitattributes", "providers/leaf/client/.gitattributes",
		"providers/leaf/sources/.gitattributes", "providers/leaf/testdata/.gitattributes", "providers/skill/.gitattributes",
		"providers/leaf/justfile", "providers/leaf/other/en.toml", "providers/leaf/manifest.toml/x", "providers/leaf/locales",
		"providers/leaf/testdata", "providers/leaf/client/manifest.toml", "providers/leaf/client/locales/en.toml",
		"providers/skill/skill/run.sh", "providers/skill/testdata/case.txt",
		"providers/records/intake.toml", "providers/records/testdata/case.txt", "providers/manifest.toml",
		"docs/tool-graph/other.toml", "skills/other/SKILL.md", "testdata/providers/sample/manifest.toml",
	}
	for _, name := range external {
		if p := change(name); p.Tier != "full" {
			t.Errorf("%s stayed in the affected tier: %+v", name, p.Reasons)
		}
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

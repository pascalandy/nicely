package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestDocumentationUnionAndScope(t *testing.T) {
	tools := []string{"tools/cmd/distill", "tools/cmd/plan", "tools/cmd/read", "tools/cmd/toolgraph"}
	for _, tc := range []struct {
		name                  string
		paths, owners         []string
		leaf, skill, testOnly bool
	}{
		{name: "pure qpdf leaf", leaf: true},
		{name: "qpdf test only", testOnly: true},
		{name: "docs", paths: []string{"docs/reference/ideas.md"}},
		{name: "project direction", paths: []string{"docs/north-star/2-vision.md", "docs/north-star/decisions/INDEX.md", "docs/reference/how-nicely-works.md"}},
		{name: "plan Markdown", paths: []string{"plan/01-project.md"}},
		{name: "plan JSON", paths: []string{"plan/waves/graph.json"}},
		{name: "README", paths: []string{"README.md"}},
		{name: "provider spec", paths: []string{"providers/qpdf/spec.md"}},
		{name: "provider spec section", paths: []string{"providers/qpdf/spec/commands.md"}},
		{name: "architecture", paths: []string{"docs/reference/architecture.md"}, owners: []string{"internal/cli"}},
		{name: "core spec", paths: []string{"docs/reference/core-spec.md"}, owners: []string{"internal/cli"}},
		{name: "global flags", paths: []string{"docs/reference/contract/global-flags.md"}, owners: []string{"internal/cli", "sdk/contract", "providers/skill"}},
		{name: "error codes", paths: []string{"docs/reference/contract/error-codes.md"}, owners: []string{"internal/cli", "sdk/contract", "providers/skill"}},
		{name: "exit codes", paths: []string{"docs/reference/contract/exit-codes.md"}, owners: []string{"internal/cli", "sdk/contract", "providers/skill"}},
		{name: "provider contract", paths: []string{"docs/reference/contract/providers.md"}, owners: []string{"internal/cli", "sdk/contract", "providers/skill"}},
		{name: "contract family", paths: []string{"docs/reference/contract/operations.md"}, owners: []string{"internal/cli", "sdk/contract", "providers/skill"}},
		{name: "mixed card", leaf: true, paths: []string{"README.md", "docs/reference/ideas.md", "plan/01-project.md", "plan/waves/graph.json", "providers/qpdf/spec.md"}},
		{name: "mixed leaf and contract", leaf: true, paths: []string{"docs/reference/contract/error-codes.md"}, owners: []string{"internal/cli", "sdk/contract", "providers/skill"}},
		{name: "code demand and fresh assertion merge", skill: true, paths: []string{"docs/reference/contract/providers.md"}, owners: []string{"internal/cli", "sdk/contract", "providers/skill"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t)
			for _, name := range tc.paths {
				data := "changed\n"
				if filepath.Ext(name) == ".json" {
					data = "{}\n"
				}
				put(t, root, name, data)
			}
			var want []string
			if len(tc.paths) > 0 {
				want = append(slices.Clone(tools), tc.owners...)
			}
			if tc.testOnly {
				put(t, root, "providers/qpdf/warnings_test.go", "package qpdf\n")
				want = append(want, "providers/qpdf", "providers/qpdf/cmd/ncly-qpdf")
			}
			if tc.leaf {
				put(t, root, "providers/qpdf/warnings.go", "package qpdf\nconst Value = 2\n")
				want = append(want, "providers/qpdf", "providers/qpdf/cmd/ncly-qpdf")
				if len(tc.paths) == 0 {
					want = append(want, "tools/cmd/distill")
				}
			}
			if tc.skill {
				put(t, root, "providers/skill/skill.go", "package skill\nconst Value = 2\n")
			}
			out := filepath.Join(t.TempDir(), "scope")
			if err := os.WriteFile(out, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			p := planned(t, root, "--github-output", out)
			integration := len(tc.paths) > 0 || tc.leaf
			if p.Tier != "affected" || p.Integration != integration {
				t.Fatalf("unexpected tier or prerequisites: %+v", p)
			}
			var got []string
			for _, target := range p.Targets {
				got = append(got, target.Dir)
				code := strings.HasPrefix(target.Dir, "providers/qpdf") || tc.skill && target.Dir == "providers/skill"
				if target.TestsOnly == code || !code && !target.Fresh {
					t.Fatalf("lost code demand or uncached assertion: %+v", target)
				}
				if tc.skill && target.Dir == "providers/skill" && !target.Fresh {
					t.Fatal("deduplication cleared assertion freshness")
				}
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Fatalf("selection expanded or omitted owners: got %v, want %v", got, want)
			}
			data, err := os.ReadFile(out)
			if err != nil || string(data) != "full="+strconv.FormatBool(p.Shared)+"\nintegration="+strconv.FormatBool(integration)+"\n" {
				t.Fatalf("CI scope output: %q, %v", data, err)
			}
		})
	}
}

func TestSharedGoAndStandaloneConsumers(t *testing.T) {
	for _, tc := range []struct{ path, data string }{
		{"cmd/ncly/main.go", "package main\nfunc main() { println(1) }\n"},
		{"internal/cli/cli.go", "package cli\nconst Value = 2\n"},
		{"sdk/contract/contract.go", "package contract\nconst Value = 2\n"},
		{"sdk/providertest/fake/main.go", "package main\nfunc main() {}\n"},
		{"sdk/providertest/guard/main.go", "package main\nfunc main() {}\n"},
		{"providers/leaf/leaf.go", "package leaf\nconst Value = 2\n"},
		{"testdata/providers/standalone/fixture.go", "package standalone\nconst Value = 2\n"},
		{"testdata/providers/standalone-named/cmd/provider/main.go", "package main\nfunc main() {}\n"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			root := fixture(t)
			if tc.path == "providers/leaf/leaf.go" {
				put(t, root, "internal/cli/cli.go", "package cli\nimport \"example.com/check-fixture/providers/leaf\"\nconst Value = leaf.Value\n")
				testGit(t, root, "add", ".")
				testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "shared reverse consumer")
				testGit(t, root, "tag", "-f", "base")
			}
			put(t, root, tc.path, tc.data)
			p := planned(t, root)
			if p.Tier != "affected" || !p.Integration {
				t.Fatalf("shared Go lost reduced phases or prerequisites: %+v", p)
			}
			modules := map[string]bool{}
			for _, target := range p.Targets {
				modules[target.Module] = true
				if target.TestsOnly || (target.Module != "." || target.Dir == "sdk/providertest" || target.Dir == "cmd/ncly") && !target.Fresh {
					t.Fatalf("broad code or dynamic freshness lost: %+v", target)
				}
			}
			if len(modules) != 4 || !selected(p, "example.com/check-fixture/providers/other") || !selected(p, "example.com/check-fixture/sdk/providertest") {
				t.Fatalf("broad Go omitted covered consumers: %+v", p)
			}
		})
	}
}

func TestMissingRequiredOwnersFailClosed(t *testing.T) {
	for _, owner := range []string{"internal/cli", "sdk/contract", "providers/skill", "tools/cmd/plan", "tools/cmd/toolgraph", "cmd/ncly"} {
		t.Run(owner, func(t *testing.T) {
			root := fixture(t)
			if err := os.RemoveAll(repositoryPath(root, owner)); err != nil {
				t.Fatal(err)
			}
			testGit(t, root, "add", ".")
			testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "missing owner")
			testGit(t, root, "tag", "-f", "base")
			put(t, root, "docs/reference/contract/error-codes.md", "changed\n")
			if owner == "cmd/ncly" {
				put(t, root, "sdk/contract/contract.go", "package contract\nconst Value = 2\n")
			}
			p := planned(t, root)
			if p.Tier != "full" || !p.Integration || !strings.Contains(strings.Join(p.Reasons, " "), owner) {
				t.Fatalf("missing required owner passed or failed elsewhere: %+v", p)
			}
		})
	}
}

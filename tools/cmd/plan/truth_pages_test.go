package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The rows of the providers can be on several pages. Each page below holds one
// provider, and the check must still see each fault that one page could hold.
func TestProviderPages(t *testing.T) {
	const header = "\n## First-party providers\n\n| Provider | Kind | Required programs | Conditional programs | Keys |\n|---|---|---|---|---|\n"
	const jq = "| `jq` | external | `jq` | none | none |\n"
	const tar = "| `tar` | external | `tar` | none | none |\n"
	page := func(root, name string) string {
		return filepath.Join(root, "docs", "reference", "providers", name)
	}
	repo := func(t *testing.T) string {
		t.Helper()
		root := repository(t)
		write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n")
		write(t, filepath.Join(root, "README.md"), "[Docs](docs/INDEX.md)\n")
		write(t, filepath.Join(root, "docs", "INDEX.md"), "[Providers](reference/providers.md) [Commands](reference/commands.md)\n")
		write(t, filepath.Join(root, "docs", "reference", "commands.md"), "# Commands\n\n## Bundled skills\n\n| Skill | When |\n|---|---|\n")
		for _, name := range []string{"jq", "tar"} {
			write(t, filepath.Join(root, "providers", name, "manifest.toml"), "domain = \""+name+"\"\n\n[programs."+name+"]\n")
			write(t, filepath.Join(root, "providers", name, "cmd", "ncly-"+name, "main.go"), "package main\n")
		}
		write(t, filepath.Join(root, "docs", "reference", "providers.md"), "# Providers\n\n[Data](providers/data.md) [Archives](providers/archives.md) [Inspect](providers/inspect.md)\n")
		write(t, page(root, "data.md"), "# Data\n"+header+jq)
		write(t, page(root, "archives.md"), "# Archives\n"+header+tar)
		write(t, page(root, "inspect.md"), "# Inspect\n\nNo table here.\n")
		return root
	}
	for name, test := range map[string]struct {
		change func(t *testing.T, root string)
		want   string
	}{
		"each provider on one page passes": {func(*testing.T, string) {}, ""},
		"link to a heading of the page passes": {func(t *testing.T, root string) {
			write(t, filepath.Join(root, "docs", "reference", "providers.md"), "# Providers\n\n[Data](providers/data.md#first-party-providers) [Archives](providers/archives.md) [Inspect](providers/inspect.md)\n")
		}, ""},
		"page in a deeper folder": {func(t *testing.T, root string) {
			write(t, page(root, filepath.Join("more", "extra.md")), "# Extra\n"+header+tar)
		}, "docs/reference/providers/more: keep only .md pages"},
		"page with another extension": {func(t *testing.T, root string) {
			write(t, page(root, "extra.markdown"), "# Extra\n"+header+tar)
		}, "docs/reference/providers/extra.markdown: keep only .md pages"},
		"page that is a link to a file": {func(t *testing.T, root string) {
			if err := os.Rename(page(root, "data.md"), filepath.Join(root, "data.md")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(root, "data.md"), page(root, "data.md")); err != nil {
				t.Fatal(err)
			}
		}, "docs/reference/providers/data.md: keep only .md pages"},
		"provider without a row": {func(t *testing.T, root string) {
			write(t, page(root, "archives.md"), "# Archives\n"+header)
		}, `docs/reference/providers.md: missing provider "tar"`},
		"theme page removed": {func(t *testing.T, root string) {
			if err := os.Remove(page(root, "archives.md")); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(root, "docs", "reference", "providers.md"), "# Providers\n\n[Data](providers/data.md) [Inspect](providers/inspect.md)\n")
		}, `docs/reference/providers.md: missing provider "tar"`},
		"theme page without a link to it": {func(t *testing.T, root string) {
			write(t, filepath.Join(root, "docs", "reference", "providers.md"), "# Providers\n\n[Data](providers/data.md) [Inspect](providers/inspect.md)\n")
		}, "docs/reference/providers/archives.md: docs/reference/providers.md does not link to this page"},
		"theme page with only an address that ends like it": {func(t *testing.T, root string) {
			write(t, filepath.Join(root, "docs", "reference", "providers.md"), "# Providers\n\n[Data](providers/data.md) [Archives](https://example.com/../../providers/archives.md) [Inspect](providers/inspect.md)\n")
		}, "docs/reference/providers/archives.md: docs/reference/providers.md does not link to this page"},
		"no table, and a file that is no page": {func(t *testing.T, root string) {
			write(t, page(root, "data.md"), "# Data\n")
			write(t, page(root, "archives.md"), "# Archives\n")
			write(t, page(root, "extra.txt"), "extra\n")
		}, "docs/reference/providers/extra.txt: keep only .md pages in docs/reference/providers\ndocs/reference/providers.md: missing First-party providers table"},
		"provider on two pages": {func(t *testing.T, root string) {
			write(t, page(root, "data.md"), "# Data\n"+header+jq+tar)
		}, `docs/reference/providers/data.md: lists provider "tar", as docs/reference/providers/archives.md does`},
		"provider twice on one page": {func(t *testing.T, root string) {
			write(t, page(root, "data.md"), "# Data\n"+header+jq+jq)
		}, `docs/reference/providers/data.md: lists provider "jq" twice`},
		"provider without a manifest": {func(t *testing.T, root string) {
			write(t, page(root, "data.md"), "# Data\n"+header+jq+strings.ReplaceAll(jq, "jq", "ghost"))
		}, `docs/reference/providers/data.md: lists provider "ghost"`},
		"wrong program names its page": {func(t *testing.T, root string) {
			write(t, page(root, "data.md"), "# Data\n"+header+strings.Replace(jq, "external | `jq`", "external | `yq`", 1))
		}, `docs/reference/providers/data.md: provider "jq" has required programs`},
	} {
		t.Run(name, func(t *testing.T) {
			root := repo(t)
			test.change(t, root)
			var out strings.Builder
			err := run([]string{"check", root}, &out)
			if test.want == "" {
				if err != nil {
					t.Fatalf("%v\n%s", err, out.String())
				}
				return
			}
			if err == nil {
				t.Fatal("check passed")
			}
			if !strings.Contains(out.String(), test.want) {
				t.Errorf("want %q in:\n%s", test.want, out.String())
			}
		})
	}
}

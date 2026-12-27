package finish

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

const (
	testGuide = "---\nname: use-nicely\ndescription: Use when asked for Nicely tasks.\n---\n[PDF](references/pdf.md)\n"
	testPage  = "| Provider | Tasks |\n|---|---|\n| `qpdf` | Inspect PDF files. |\n"
)

func TestTaskCatalog(t *testing.T) {
	for name, tc := range map[string]struct {
		guide, page, extra string
		valid              bool
	}{
		"valid":             {testGuide, testPage, "", true},
		"wrong name":        {strings.Replace(testGuide, "use-nicely", "other", 1), testPage, "", false},
		"empty description": {strings.Replace(testGuide, "Use when asked for Nicely tasks.", "", 1), testPage, "", false},
		"long description":  {strings.Replace(testGuide, "Nicely", strings.Repeat("x", 1024), 1), testPage, "", false},
		"invalid yaml":      {strings.Replace(testGuide, "Use", "[Use", 1), testPage, "", false},
		"orphan":            {testGuide, testPage, testPage, false},
		"example only":      {strings.Split(testGuide, "[PDF]")[0] + "```md\n[PDF](references/pdf.md)\n```\n", testPage, "", false},
		"inline only":       {strings.Split(testGuide, "[PDF]")[0] + "`[PDF](references/pdf.md)`\n", testPage, "", false},
		"missing link":      {strings.Split(testGuide, "[PDF]")[0], testPage, "", false},
		"missing page":      {testGuide + "[More](references/more.md)\n", testPage, "", false},
		"outside":           {testGuide + "[More](../more.md)\n", testPage, "", false},
		"duplicate link":    {testGuide + "[Other](references/pdf.md)\n", testPage, "", false},
		"duplicate row":     {testGuide, testPage + "| `qpdf` | Split PDF files. |\n", "", false},
		"duplicate pages":   {testGuide + "[More](references/more.md)\n", testPage, testPage, false},
		"only in prose":     {testGuide, strings.Replace(testPage, "`qpdf`", "`other`", 1) + "Inspect with qpdf.\n", "", false},
		"no tasks":          {testGuide, strings.Replace(testPage, "Inspect PDF files.", "", 1), "", false},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "skills/use-nicely/references")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			write := func(path, data string) {
				if err := os.WriteFile(filepath.Join(root, path), []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.MkdirAll(filepath.Join(root, filepath.Dir(GraphFile)), 0o700); err != nil {
				t.Fatal(err)
			}
			const graph = "[tool.qpdf]\nkind='cli'\nstatus='distilled'\nprovider='qpdf'\n"
			write(GraphFile, graph)
			write(GuideFile, tc.guide)
			write("skills/use-nicely/references/pdf.md", tc.page)
			if tc.extra != "" {
				write("skills/use-nicely/references/more.md", tc.extra)
			}
			if _, err := Registered(root, "qpdf", ""); (err == nil) != tc.valid {
				t.Fatalf("registration: %v", err)
			}
			if !tc.valid {
				return
			}
			write(GraphFile, graph+"[tool.extra]\nkind='cli'\nstatus='distilled'\nprovider='extra'\n")
			if _, err := Registered(root, "extra", ""); err == nil {
				t.Fatal("accepted missing provider")
			}
			write("skills/use-nicely/references/pdf.md", tc.page+"| `extra` | Join PDF pages. |\n")
			if _, err := Registered(root, "extra", ""); err != nil {
				t.Fatal(err)
			}
			if data, err := os.ReadFile(filepath.Join(root, GuideFile)); err != nil || string(data) != testGuide {
				t.Fatal("adding a provider changed the guide")
			}
		})
	}
}

func TestCatalogMatchesManifests(t *testing.T) {
	repo := filepath.Join("..", "..", "..", "..")
	installed := t.TempDir()
	if err := os.CopyFS(filepath.Join(installed, "skills/use-nicely"), os.DirFS(filepath.Join(repo, "skills/use-nicely"))); err != nil {
		t.Fatal(err)
	}
	providers, file, err := readCatalog(installed)
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	manifests, err := filepath.Glob(filepath.Join(repo, "providers", "*", "manifest.toml"))
	if err != nil || len(manifests) == 0 {
		t.Fatalf("manifest discovery: %v", err)
	}
	for _, path := range manifests {
		var manifest struct{ Domain, Name string }
		if _, err := toml.DecodeFile(path, &manifest); err != nil {
			t.Fatal(err)
		}
		slug := manifest.Domain
		if slug == "" {
			slug = filepath.Base(filepath.Dir(path))
		}
		if manifest.Name != "" {
			slug += "-" + manifest.Name
		}
		if providers[slug] == "" {
			t.Errorf("missing tasks for %s", slug)
		}
		delete(providers, slug)
	}
	for slug, file := range providers {
		t.Errorf("%s: unknown provider %s", file, slug)
	}
}

func TestCatalogExamples(t *testing.T) {
	if got := guideProse("``run `[example](bad)` here`` [real](ok)"); got != " [real](ok)" {
		t.Fatal(got)
	}
	const table = "| Provider | Tasks |\n|---|---|\n| `demo` | Read files |\n"
	if err := readTasks("~~~\n"+table, "example", map[string]string{}); err == nil {
		t.Fatal("accepted an example table")
	}
	if err := readTasks(table, "example", map[string]string{}); err != nil {
		t.Fatal(err)
	}
	if got := guideProse("> [example](bad)\n[real](ok)"); got != "[real](ok)" {
		t.Fatal(got)
	}
}

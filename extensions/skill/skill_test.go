package skill

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/extension"
)

func TestTheExtensionMatchesItsManifest(t *testing.T) {
	if err := extension.Check(Extension); err != nil {
		t.Fatal(err)
	}
}

// Each bundled skill sits in a folder named after it, so gather keeps one
// skill per name. The bundled skills are the topics of spec.md.
func TestTheBundledSkillsAreNamedAfterTheirFolders(t *testing.T) {
	var names []string
	for _, k := range bundledSkills() {
		names = append(names, k.Name)
		if _, err := fs.Stat(bundled, k.Name+"/SKILL.md"); err != nil {
			t.Errorf("the bundled skill %s is not in the folder %s", k.Name, k.Name)
		}
	}
	want := []string{"nicely", "nicely-auth", "nicely-extensions", "nicely-provider", "nicely-runs"}
	if !slices.Equal(names, want) {
		t.Errorf("the bundled skills are %v, want %v", names, want)
	}
}

// The agent of nicely-provider works in a Nicely checkout. So the skill names
// files of the checkout, such as review.md beside it, which ncly does not
// embed. A move of one of them fails this test until the skill follows it.
func TestTheNicelyProviderSkillNamesFilesOfTheCheckout(t *testing.T) {
	skill, err := fs.ReadFile(bundled, "nicely-provider/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	files := regexp.MustCompile("`((?:docs|extensions|scripts)/[^`<>]+\\.(?:md|sh))`").FindAllStringSubmatch(string(skill), -1)
	if !slices.ContainsFunc(files, func(file []string) bool { return file[1] == "extensions/skill/nicely-provider/review.md" }) {
		t.Error("the nicely-provider skill does not name extensions/skill/nicely-provider/review.md")
	}
	for _, file := range files {
		if _, err := os.Stat(filepath.Join("..", "..", file[1])); err != nil {
			t.Errorf("the nicely-provider skill names %s, which the checkout lacks", file[1])
		}
	}
}

// The nicely-extensions skill quotes the install rule of "Release and
// install" in the contract, which stays its one source. A change of the rule
// fails this test until the quote follows it.
func TestTheNicelyExtensionsSkillQuotesTheInstallRule(t *testing.T) {
	contract, err := os.ReadFile("../../docs/north-star/contract/extensions.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(contract), "\n### Release and install\n")
	if !ok {
		t.Fatal("extensions.md has no section Release and install")
	}
	section, _, _ = strings.Cut(section, "\n#")
	rule := strings.Split(section, "\n")
	skill, err := fs.ReadFile(bundled, "nicely-extensions/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	var quotes []string
	for line := range strings.SplitSeq(string(skill), "\n") {
		if quote, ok := strings.CutPrefix(line, "> "); ok {
			quotes = append(quotes, quote)
			if !slices.Contains(rule, quote) {
				t.Errorf("the nicely-extensions skill quotes %q, which Release and install in extensions.md lacks", quote)
			}
		}
	}
	if !slices.ContainsFunc(quotes, func(quote string) bool { return strings.HasPrefix(quote, "A user installs a fixed version with ") }) {
		t.Error("the nicely-extensions skill does not quote the install rule of Release and install in extensions.md")
	}
}

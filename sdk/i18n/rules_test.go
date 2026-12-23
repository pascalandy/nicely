package i18n

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pascalandy/nicely/sdk/contract"
)

// TestEveryCatalogFollowsTheRules walks every catalog folder of the
// repository, core's, the SDK's, and each provider's, as SDK in
// contract.md asks. It checks that core and the SDK share no ID. It skips
// template/, whose catalog is a Copier source: provider.Check checks the
// catalog that it renders, in scripts/template-test.sh.
func TestEveryCatalogFollowsTheRules(t *testing.T) {
	root := filepath.Join("..", "..")
	owners := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules" || path == filepath.Join(root, "template")):
			return filepath.SkipDir
		case !d.IsDir() || d.Name() != "locales":
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		domain := ""
		if parent := filepath.Dir(filepath.Dir(rel)); filepath.Base(parent) == "providers" {
			data, err := os.ReadFile(filepath.Join(filepath.Dir(path), "manifest.toml"))
			if err != nil {
				return err
			}
			manifest, err := contract.ParseManifest(data, "")
			if err != nil {
				return err
			}
			domain = manifest.Slug()
		}
		if err := CheckCatalogs(os.DirFS(path), domain); err != nil {
			t.Errorf("%s: %v", rel, err)
		}
		en, err := readCatalog(os.DirFS(path), "en.toml")
		owners[filepath.ToSlash(rel)] = slices.Sorted(maps.Keys(en))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	core, sdk := owners["internal/cli/locales"], owners["sdk/i18n/locales"]
	if len(core) == 0 || len(sdk) == 0 {
		t.Fatalf("found the catalog folders %v, want core's and the SDK's among them", slices.Sorted(maps.Keys(owners)))
	}
	for _, id := range core {
		if slices.Contains(sdk, id) {
			t.Errorf("core's catalog and the SDK's both hold %s", id)
		}
	}
}

func TestCheckCatalogsEnglishDescriptionAndPrefix(t *testing.T) {
	noDesc := fstest.MapFS{
		"en.toml": {Data: []byte("[\"hello.hi\"]\nother = \"Hello\"\n")},
	}
	if err := CheckCatalogs(noDesc, "hello"); err == nil || !strings.Contains(err.Error(), "no description") {
		t.Errorf("missing description: got %v, want error", err)
	}
	badPrefix := fstest.MapFS{
		"en.toml": {Data: []byte("[\"other.hi\"]\ndescription = \"d\"\nother = \"Hello\"\n")},
	}
	if err := CheckCatalogs(badPrefix, "hello"); err == nil || !strings.Contains(err.Error(), `does not start with "hello."`) {
		t.Errorf("wrong domain prefix: got %v, want error", err)
	}
}

func TestCheckCatalogsRefusesInvalidLanguageTagFilename(t *testing.T) {
	en := "[\"hi\"]\ndescription = \"d\"\nother = \"Hello\"\n"
	tr := "[\"hi\"]\nother = \"Bonjour\"\n"
	for _, bad := range []string{"fr_CA.toml", "fr-ca.toml", "in.toml", "en-XA.toml", "xx-YY.toml", "und.toml", "en-Latn.toml"} {
		fsys := fstest.MapFS{
			"en.toml": {Data: []byte(en)},
			bad:       {Data: []byte(tr)},
		}
		if err := CheckCatalogs(fsys, ""); err == nil || !strings.Contains(err.Error(), "canonical language tag") {
			t.Errorf("%s: got %v, want canonical language tag refusal", bad, err)
		}
	}
}

func TestCheckCatalogsExtraKeyRefusedMissingKeyAllowed(t *testing.T) {
	en := "[\"a\"]\ndescription = \"d\"\nother = \"Hello\"\n\n[\"b\"]\ndescription = \"d\"\nother = \"World\"\n"
	// Missing key "b" is allowed in CheckCatalogs (blocks release only).
	partial := fstest.MapFS{
		"en.toml":    {Data: []byte(en)},
		"fr-CA.toml": {Data: []byte("[\"a\"]\nother = \"Bonjour\"\n")},
	}
	if err := CheckCatalogs(partial, ""); err != nil {
		t.Errorf("missing key in translation: got %v, want nil", err)
	}
	// Extra key "c" is refused.
	extra := fstest.MapFS{
		"en.toml":    {Data: []byte(en)},
		"fr-CA.toml": {Data: []byte("[\"a\"]\nother = \"Bonjour\"\n\n[\"c\"]\nother = \"Extra\"\n")},
	}
	if err := CheckCatalogs(extra, ""); err == nil || !strings.Contains(err.Error(), "fr-CA.toml holds c, which en.toml lacks") {
		t.Errorf("extra key in translation: got %v, want refusal", err)
	}
}

func TestCheckCatalogsTranslationDescriptionRule(t *testing.T) {
	en := "[\"hi\"]\ndescription = \"Greeting\"\nother = \"Hello\"\n"
	for name, tr := range map[string]string{
		"normal description":       "[\"hi\"]\ndescription = \"Greeting\"\nother = \"Bonjour\"\n",
		"empty description":        "[\"hi\"]\ndescription = \"\"\nother = \"Bonjour\"\n",
		"same as english no text":  "[\"hi\"]\ndescription = \"Same as English:   \"\nother = \"Hello\"\n",
		"same as english modified": "[\"hi\"]\ndescription = \"Same as English: brand\"\nother = \"Bonjour\"\n",
	} {
		fsys := fstest.MapFS{
			"en.toml":    {Data: []byte(en)},
			"fr-CA.toml": {Data: []byte(tr)},
		}
		if err := CheckCatalogs(fsys, ""); err == nil {
			t.Errorf("%s: CheckCatalogs accepted it", name)
		}
	}
	valid := fstest.MapFS{
		"en.toml":    {Data: []byte(en)},
		"fr-CA.toml": {Data: []byte("[\"hi\"]\ndescription = \"Same as English: international term\"\nother = \"Hello\"\n")},
	}
	if err := CheckCatalogs(valid, ""); err != nil {
		t.Errorf("valid Same as English exemption: got %v", err)
	}
}

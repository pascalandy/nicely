package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/pascalandy/nicely/sdk/i18n"
)

func setupFixtureRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "internal/cli/locales/en.toml"), `
["root.first"]
description = "First core entry."
other = "First"

["root.second"]
description = "Second core entry."
one = "{{.Count}} file"
other = "{{.Count}} files"
`)
	writeFile(t, filepath.Join(root, "sdk/i18n/locales/en.toml"), `
["sdk.unit"]
description = "Unit symbol."
one = "{{.N}} ms"
other = "{{.N}} ms"

["sdk.help"]
description = "Help heading."
other = "Help"
`)
	writeFile(t, filepath.Join(root, "providers/hello/manifest.toml"), "format_version = 1\ncontract_version = 1\ndomain = \"hello\"\n")
	writeFile(t, filepath.Join(root, "providers/hello/locales/en.toml"), `
["hello.summary"]
description = "Summary of hello."
other = "Greet people"
`)
	// Testdata locales must be ignored by release and exceptions.
	writeFile(t, filepath.Join(root, "testdata/providers/fake/locales/en.toml"), `
["fake.summary"]
description = "Fixture."
other = "Fake"
`)
	return root
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.TrimLeft(content, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseGateReportsEveryOwnerAndSkipsTestdata(t *testing.T) {
	root := setupFixtureRepo(t)
	var out, errBuf bytes.Buffer
	code := run([]string{"--root", root, "release"}, &out, &errBuf)
	if code != 1 {
		t.Fatalf("release without translations: exit %d, want 1", code)
	}
	got := errBuf.String()
	for _, want := range []string{
		"internal/cli/locales/fr-CA.toml: missing language catalog",
		"sdk/i18n/locales/ja.toml: missing language catalog",
		"providers/hello/locales/ru.toml: missing language catalog",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("release stderr missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "testdata") {
		t.Errorf("release scanned testdata:\n%s", got)
	}
}

func TestTodoPrintsValidTOMLWithFormsAndStatus(t *testing.T) {
	root := setupFixtureRepo(t)
	stale := "[\"root.first\"]\nhash = \"sha256-stale\"\nother = \"Premier\"\n"
	writeFile(t, filepath.Join(root, "internal/cli/locales/ru.toml"), stale)

	var out, errBuf bytes.Buffer
	code := run([]string{"--root", root, "todo", "ru", "core"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("todo ru core failed (%d): %s", code, errBuf.String())
	}
	var parsed map[string]struct {
		Owner       string            `toml:"owner"`
		Status      string            `toml:"status"`
		Description string            `toml:"description"`
		Forms       []string          `toml:"forms"`
		En          map[string]string `toml:"en"`
	}
	if err := toml.Unmarshal(out.Bytes(), &parsed); err != nil {
		t.Fatalf("todo output is not valid TOML: %v\n%s", err, out.String())
	}
	first := parsed["root.first"]
	if first.Owner != "core" || first.Status != "stale" || first.Description != "First core entry." || !slices.Equal(first.Forms, []string{"other"}) || first.En["other"] != "First" {
		t.Errorf("unexpected root.first todo: %+v", first)
	}
	second := parsed["root.second"]
	if second.Status != "missing" || !slices.Equal(second.Forms, []string{"one", "few", "many", "other"}) || second.En["one"] != "{{.Count}} file" || second.En["other"] != "{{.Count}} files" {
		t.Errorf("unexpected root.second todo: %+v", second)
	}

	// Japanese needs only other for plural entries.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--root", root, "todo", "ja", "core"}, &out, &errBuf); code != 0 {
		t.Fatalf("todo ja core failed (%d): %s", code, errBuf.String())
	}
	parsed = nil
	if err := toml.Unmarshal(out.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(parsed["root.second"].Forms, []string{"other"}) {
		t.Errorf("ja forms = %v, want [other]", parsed["root.second"].Forms)
	}
}

func TestApplyMergesOrdersStampsDropsAndRefusesInvalid(t *testing.T) {
	root := setupFixtureRepo(t)
	// Existing fr-CA has an obsolete entry and an untouched stale entry.
	existing := `
["root.obsolete"]
hash = "sha256-gone"
other = "Obsolète"

["root.second"]
hash = "sha256-old"
one = "{{.Count}} fichier"
other = "{{.Count}} fichiers"
`
	writeFile(t, filepath.Join(root, "internal/cli/locales/fr-CA.toml"), existing)

	// Apply only root.first via a relative path from cwd.
	work := t.TempDir()
	writeFile(t, filepath.Join(work, "patch.toml"), `
["root.first"]
other = "Premier"
`)
	var out, errBuf bytes.Buffer
	code := run([]string{"--root", root, "--cwd", work, "apply", "fr-CA", "core", "patch.toml"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("apply failed (%d): %s", code, errBuf.String())
	}
	target := filepath.Join(root, "internal/cli/locales/fr-CA.toml")
	firstBytes, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	got := string(firstBytes)
	if strings.Contains(got, "root.obsolete") {
		t.Errorf("apply kept obsolete entry:\n%s", got)
	}
	firstIdx := strings.Index(got, `["root.first"]`)
	secondIdx := strings.Index(got, `["root.second"]`)
	if firstIdx < 0 || secondIdx < 0 || firstIdx > secondIdx {
		t.Errorf("apply did not preserve en.toml order:\n%s", got)
	}
	wantFirstHash := i18n.Hash(i18n.Forms{Other: "First"})
	if !strings.Contains(got, `hash = "`+wantFirstHash+`"`) {
		t.Errorf("apply did not stamp root.first hash:\n%s", got)
	}
	if !strings.Contains(got, `hash = "sha256-old"`) {
		t.Errorf("apply overwrote untouched root.second hash:\n%s", got)
	}

	// Re-applying the same patch writes the exact same bytes.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--root", root, "--cwd", work, "apply", "fr-CA", "core", "patch.toml"}, &out, &errBuf); code != 0 {
		t.Fatalf("second apply failed (%d): %s", code, errBuf.String())
	}
	secondBytes, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(firstBytes, secondBytes) {
		t.Errorf("apply format is not stable:\nfirst:\n%s\nsecond:\n%s", firstBytes, secondBytes)
	}

	// Refused by CheckCatalogs: extra key or left in English leaves file unchanged.
	writeFile(t, filepath.Join(work, "bad.toml"), `
["root.first"]
other = "First"
`)
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--root", root, "--cwd", work, "apply", "fr-CA", "core", "bad.toml"}, &out, &errBuf); code != 1 {
		t.Fatalf("apply accepted untranslated English: exit %d", code)
	}
	afterBad, _ := os.ReadFile(target)
	if !bytes.Equal(firstBytes, afterBad) {
		t.Errorf("failed apply modified the target file")
	}
}

func TestExceptionsPrintsExplicitAndGlossaryExemptions(t *testing.T) {
	root := setupFixtureRepo(t)
	writeFile(t, filepath.Join(root, "sdk/i18n/locales/de.toml"), `
["sdk.unit"]
one = "{{.N}} ms"
other = "{{.N}} ms"

["sdk.help"]
description = "Same as English: test reason"
other = "Help"
`)
	var out, errBuf bytes.Buffer
	if code := run([]string{"--root", root, "exceptions"}, &out, &errBuf); code != 0 {
		t.Fatalf("exceptions failed (%d): %s", code, errBuf.String())
	}
	got := out.String()
	for _, want := range []string{
		"sdk/i18n/locales/de.toml sdk.help: Same as English: test reason",
		"sdk/i18n/locales/de.toml sdk.unit: glossary (ms)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("exceptions output missing %q:\n%s", want, got)
		}
	}
}

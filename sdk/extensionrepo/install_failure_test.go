package extensionrepo

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFailedReinstallKeepsThePreviousInstall replaces a working install, and
// the publication of its manifest fails. Extension repository in contract.md
// says that a failed sidecar publication keeps the previous executable. Its
// catalogs and skill must stay too, or discovery reports EXTENSION_INVALID.
// verification/install models this case.
func TestFailedReinstallKeepsThePreviousInstall(t *testing.T) {
	dir := t.TempDir()
	name := "ncly-sample"
	previous := map[string]string{
		name:                      "old program",
		name + ".toml":            "old manifest",
		name + ".locales/en.toml": "old catalog",
		name + ".skill/SKILL.md":  "old skill",
	}
	for path, text := range previous {
		writeFile(t, filepath.Join(dir, path), text)
	}
	err := install(dir, name, func(stage string) error {
		// A folder cannot replace the installed manifest file, so the first
		// rename of the publication fails, after the move of the old sidecars.
		writeFile(t, filepath.Join(stage, name+".toml", "x"), "new")
		for _, path := range []string{name, name + ".locales/en.toml", name + ".skill/SKILL.md"} {
			writeFile(t, filepath.Join(stage, path), "new")
		}
		return nil
	})
	if err == nil {
		t.Fatal("install passed, but its manifest could not be published")
	}
	for path, text := range previous {
		data, readErr := os.ReadFile(filepath.Join(dir, path))
		if readErr != nil || string(data) != text {
			t.Errorf("%s after the failed install: %q, %v; want %q", path, data, readErr, text)
		}
	}
}

// writeFile writes text at path, with each missing parent folder.
func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

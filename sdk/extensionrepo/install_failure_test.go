package extensionrepo

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFailedReinstallKeepsThePreviousInstall replaces a working install, and
// one rename of the publication fails. Extension repository in contract.md
// says that a failed install restores the previous install. Its catalogs and
// skill must stay too, or discovery reports EXTENSION_INVALID.
// verification/install models this case.
func TestFailedReinstallKeepsThePreviousInstall(t *testing.T) {
	name := "ncly-sample"
	previous := map[string]string{
		name:                      "old program",
		name + ".toml":            "old manifest",
		name + ".locales/en.toml": "old catalog",
		name + ".skill/SKILL.md":  "old skill",
	}
	// A folder cannot replace an installed file, so its rename fails. The
	// manifest is the first rename of the publication, and the executable the last.
	for _, blocked := range []string{name + ".toml", name} {
		dir := t.TempDir()
		for path, text := range previous {
			writeFile(t, filepath.Join(dir, path), text)
		}
		err := install(dir, name, func(stage string) error {
			for _, path := range []string{name, name + ".toml", name + ".locales/en.toml", name + ".skill/SKILL.md"} {
				if path == blocked {
					path = filepath.Join(path, "x")
				}
				writeFile(t, filepath.Join(stage, path), "new")
			}
			return nil
		})
		if err == nil {
			t.Fatalf("install passed, but %s could not be published", blocked)
		}
		for path, text := range previous {
			data, readErr := os.ReadFile(filepath.Join(dir, path))
			if readErr != nil || string(data) != text {
				t.Errorf("%s after the failed publication of %s: %q, %v; want %q", path, blocked, data, readErr, text)
			}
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

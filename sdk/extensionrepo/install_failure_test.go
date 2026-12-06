package extensionrepo

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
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
		if stages, _ := filepath.Glob(filepath.Join(dir, ".install.*")); len(stages) != 0 {
			t.Errorf("each kept file went back after the failed publication of %s, but the stages %v stay", blocked, stages)
		}
	}
}

// TestFailedReinstallKeepsAManifestLink replaces an install whose manifest is
// a symlink, and the publication of the executable fails. Extension
// repository in contract.md says that a failed install restores the previous
// install, so the link must come back, not the new manifest.
func TestFailedReinstallKeepsAManifestLink(t *testing.T) {
	name := "ncly-sample"
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, name), "old program")
	writeFile(t, filepath.Join(dir, "manifest.toml"), "old manifest")
	link := filepath.Join(dir, name+".toml")
	if err := os.Symlink("manifest.toml", link); err != nil {
		t.Fatal(err)
	}
	err := install(dir, name, func(stage string) error {
		// A folder cannot replace the installed executable, so its rename fails.
		for _, path := range []string{filepath.Join(name, "x"), name + ".toml"} {
			writeFile(t, filepath.Join(stage, path), "new")
		}
		return nil
	})
	if err == nil {
		t.Fatal("install passed, but the executable could not be published")
	}
	target, linkErr := os.Readlink(link)
	data, readErr := os.ReadFile(link)
	if linkErr != nil || target != "manifest.toml" || readErr != nil || string(data) != "old manifest" {
		t.Errorf("after the failed publication, %s links to %q, %v, and holds %q, %v; want a link to manifest.toml", link, target, linkErr, data, readErr)
	}
}

// TestFailedRestoreKeepsTheStage fails the publication of the catalogs, as a
// full disk can. The restore then puts the old catalogs back, and the stage
// goes. When the old catalogs cannot go back either, Extension repository in
// contract.md says that the stage stays with them. The error then gives both
// failures and the folder of the stage. verification/install models this case.
func TestFailedRestoreKeepsTheStage(t *testing.T) {
	name := "ncly-sample"
	t.Cleanup(func() { rename = os.Rename })
	for _, restoreFails := range []bool{false, true} {
		dir := t.TempDir()
		files := []string{name, name + ".toml", name + ".locales/en.toml", name + ".skill/SKILL.md"}
		for _, path := range files {
			writeFile(t, filepath.Join(dir, path), "old")
		}
		rename = func(from, to string) error {
			publish := filepath.Base(from) == name+".locales" && filepath.Dir(to) == dir
			if publish || restoreFails && filepath.Base(from) == "previous-"+name+".locales" {
				return &os.LinkError{Op: "rename", Old: from, New: to, Err: syscall.ENOSPC}
			}
			return os.Rename(from, to)
		}
		err := install(dir, name, func(stage string) error {
			for _, path := range files {
				writeFile(t, filepath.Join(stage, path), "new")
			}
			return nil
		})
		stages, globErr := filepath.Glob(filepath.Join(dir, ".install.*"))
		if globErr != nil {
			t.Fatal(globErr)
		}
		failures := 1
		if restoreFails {
			failures = 2
		}
		if err == nil || strings.Count(err.Error(), syscall.ENOSPC.Error()) != failures {
			t.Errorf("restore fails %v: install gave %v, want %d failures", restoreFails, err, failures)
		}
		for _, path := range files {
			data, readErr := os.ReadFile(filepath.Join(dir, path))
			if restoreFails && path == name+".locales/en.toml" {
				if len(stages) != 1 || !strings.Contains(err.Error(), stages[0]) {
					t.Fatalf("the old catalogs could not go back, and the stages are %v, with the error %v", stages, err)
				}
				data, readErr = os.ReadFile(filepath.Join(stages[0], "previous-"+path))
			}
			if readErr != nil || string(data) != "old" {
				t.Errorf("restore fails %v: %s holds %q, %v; want old", restoreFails, path, data, readErr)
			}
		}
		if !restoreFails && len(stages) != 0 {
			t.Errorf("each kept file went back, but the stages %v stay", stages)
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

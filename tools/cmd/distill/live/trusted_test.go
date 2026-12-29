package live

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A folder added here widens what the live runner trusts, so this test names each one.
func TestTrustedDirs(t *testing.T) {
	if want := []string{"/usr/bin", "/usr/local/bin", "/usr/bin/vendor_perl"}; !slices.Equal(trustedDirs, want) {
		t.Fatalf("trusted folders %q, want %q", trustedDirs, want)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	install := func(parts ...string) string {
		path := filepath.Join(append([]string{root}, parts...)...)
		must(t, os.MkdirAll(filepath.Dir(path), 0o700))
		put(t, path, "#!/bin/sh\necho 13.68\n")
		must(t, os.Chmod(path, 0o700))
		return path
	}
	dirs := []string{filepath.Join(root, "bin"), filepath.Join(root, "bin/vendor_perl")}
	b := Binding{Executable: "exiftool"}
	vendor := install("bin/vendor_perl/exiftool")
	for path, accepted := range map[string]bool{
		vendor:                                  true,
		install("home/exiftool"):                false,
		install("bin/site_perl/exiftool"):       false,
		install("bin/vendor_perl/sub/exiftool"): false,
		install("bin/vendor_perl/other"):        false,
	} {
		if err := installedIn(dirs, b, Plan{Program: path}); (err == nil) != accepted {
			t.Errorf("%s: %v", path, err)
		}
	}
	// The real list trusts no copy outside /usr, even under the approved name.
	if safeLocal(b, Plan{Program: vendor}) == nil {
		t.Error("accepted a program outside /usr")
	}
	// A trusted name can be a link. Run resolves it, and confined refuses a target outside /usr.
	link := filepath.Join(root, "bin/exiftool")
	must(t, os.Symlink(install("home/other/exiftool"), link))
	must(t, installedIn(dirs, b, Plan{Program: link}))
	program, err := filepath.EvalSymlinks(link)
	must(t, err)
	if confined(program) == nil {
		t.Error("accepted a link that leaves /usr")
	}
}

func TestLookupTrusted(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	makeBin := func(mode os.FileMode, parts ...string) string {
		path := filepath.Join(append([]string{root}, parts...)...)
		put(t, path, "#!/bin/sh\nexit 0\n")
		must(t, os.Chmod(path, mode))
		return path
	}
	shimDir := filepath.Join(root, "shims")
	trustedDir := filepath.Join(root, "trusted")
	shimTool := makeBin(0o700, "shims", "demo")
	trustedTool := makeBin(0o700, "trusted", "demo")
	onlyPath := makeBin(0o700, "shims", "custom")
	makeBin(0o600, "nonexec", "demo")
	t.Setenv("PATH", shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	dirs := []string{filepath.Join(root, "nonexec"), trustedDir}
	got, err := lookupTrustedIn(dirs, "demo")
	must(t, err)
	if got != trustedTool || got == shimTool {
		t.Fatalf("lookupTrustedIn(demo) = %q, want %q", got, trustedTool)
	}
	got, err = lookupTrustedIn(dirs, "custom")
	must(t, err)
	if got != onlyPath {
		t.Fatalf("lookupTrustedIn(custom) = %q, want %q", got, onlyPath)
	}
	// A fake executable earlier on PATH must not shadow a trusted system binary.
	fakeSh := makeBin(0o700, "shims", "sh")
	got, err = LookupTrusted("sh")
	must(t, err)
	if got == fakeSh || !slices.Contains(trustedDirs, filepath.Dir(got)) {
		t.Fatalf("LookupTrusted(sh) = %q, shadowed by %q", got, fakeSh)
	}
}

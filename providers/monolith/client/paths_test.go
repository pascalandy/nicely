package client

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBaseDirFromSymlinkedWorkingDirectory(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"logical/images", "physical/site", "physical/images/deep"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	site := filepath.Join(root, "logical/site")
	if err := os.Symlink("../physical/site", site); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../images", filepath.Join(site, "assets")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(site)
	want := filepath.Join(root, "physical/images")
	for _, raw := range []string{"assets", "../images", "assets/deep/..", filepath.Join(site, "assets")} {
		got, err := resolveBaseDir(raw)
		if err != nil || got != want {
			t.Errorf("resolveBaseDir(%q) = %q, %v, want %q", raw, got, err, want)
		}
	}
}

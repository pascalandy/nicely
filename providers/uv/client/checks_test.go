package client

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateTree(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "kept")
	if os.WriteFile(outside, nil, 0o600) != nil || os.Chmod(outside, 0o644) != nil || os.Symlink(outside, filepath.Join(dir, "link")) != nil {
		t.Fatal("fixture")
	}
	lock := filepath.Join(dir, ".lock")
	if os.WriteFile(lock, nil, 0o600) != nil || os.Chmod(lock, 0o666) != nil || restrictTree(dir) != nil {
		t.Fatal("restrict")
	}
	for path, want := range map[string]os.FileMode{lock: 0o600, outside: 0o644} {
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != want {
			t.Fatal(path, err)
		}
	}
}

func TestVerifiedEmpties(t *testing.T) {
	for job, diag := range map[string]string{"pip-freeze": "Using Python", "workspace-list-scripts": "--scripts"} {
		if decode(job, nil, diag) != "" || decode(job, nil, "") != nil {
			t.Fatal(job)
		}
	}
}

func TestNormalizedProject(t *testing.T) {
	if normalize("My_._App") != "my-app" {
		t.Fatal("normalization")
	}
	for _, v := range []string{"requests>=2.0", "PyYAML==6.0", "typing_extensions==4.0", "Demo[cli]>=1,<3"} {
		if !requirement.MatchString(v) {
			t.Error(v)
		}
	}
	for _, v := range []string{"--index", "a @ https://example.invalid", "../file"} {
		if requirement.MatchString(v) {
			t.Error(v)
		}
	}
}

func TestWheelSafety(t *testing.T) {
	for _, pkg := range []string{"demo", "sitecustomize", "usercustomize"} {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for _, n := range []string{pkg + "/", pkg + "/__init__.py", pkg + "-1.0.dist-info/", pkg + "-1.0.dist-info/METADATA"} {
			if _, err := z.Create(n); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), pkg+"-1.0-py2.py3-none-any.whl")
		if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, ok := loadWheel(path); ok != (pkg == "demo") {
			t.Fatal(pkg)
		}
		if os.WriteFile(path, b.Bytes()[:12], 0o600) != nil {
			t.Fatal("truncate")
		}
		if _, ok := loadWheel(path); ok {
			t.Fatal("truncated wheel")
		}
	}
}

func TestEscapingLinks(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, dir+"/wheels-v8"); err != nil {
		t.Fatal(err)
	}
	if cacheLinks(dir) || noLinks(dir) {
		t.Fatal("external directory accepted")
	}
	if _, ok := localDirectory(dir + "/wheels-v8"); ok {
		t.Fatal("symlink destination accepted")
	}
	if _, ok := localDirectory(dir + "/wheels-v8/.."); ok {
		t.Fatal("physical parent changed")
	}
	if _, ok := localDirectory(dir + "/missing/.."); ok {
		t.Fatal("missing component cleaned")
	}
}

func TestShellPathIsOneEntry(t *testing.T) {
	if shellSafe.MatchString("/tmp/bin:relative") || !shellSafe.MatchString("/tmp/my bin") {
		t.Fatal("invalid PATH entry check")
	}
}

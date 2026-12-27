package gocli

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestPrivateHome(t *testing.T) {
	bin, home, config, tmp := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("TMPDIR", tmp)
	t.Setenv("PATH", bin)
	script := `#!/bin/sh
set -eu
for dir in "$HOME" "$XDG_CONFIG_HOME"; do
 /bin/mkdir -p "$dir"
 echo count > "$dir/probe-count"
done
if [ "$1" = version ]; then echo 'go version go1.27.5 linux/amd64'; fi
`
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	src, dest := t.TempDir(), filepath.Join(t.TempDir(), "copy")
	for _, mode := range []string{"dry-run", "force"} {
		c := call(t, "go fmt", src, dest)
		c.Flags = map[string]string{mode: "true"}
		if o := Provider.Handlers[c.Path](t.Context(), c); len(o.Errors) > 0 {
			t.Fatalf("%s: %+v", mode, o)
		}
		for _, dir := range []string{home, config, tmp} {
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 0 {
				t.Errorf("%s changed %s: %v %v", mode, dir, entries, err)
			}
		}
	}
}

func TestInvalidProjectOperands(t *testing.T) {
	fake(t, "exit 99")
	src, root := t.TempDir(), t.TempDir()
	out := filepath.Join(root, "out")
	link := filepath.Join(root, "alias")
	if err := os.Symlink(src, link); err != nil {
		t.Fatal(err)
	}
	refuse := func(path string, args ...string) {
		t.Helper()
		providertest.Refuses(t, Provider, call(t, path, args...), contract.Verdict{Lead: "GO_INVALID_INPUT", Exit: contract.ExitUsage}, out)
	}
	refuse("go build", src, filepath.Join(src, "out"))
	refuse("go build", src, filepath.Join(link, "out"))
	refuse("go env-set", src, "2", out)
	for _, path := range []string{"go mod-edit", "go get", "go work-use"} {
		for _, v := range []string{"-", "..", "/", "x=/outside", "a b"} {
			t.Run(path+"/"+v, func(t *testing.T) {
				providertest.Refuses(t, Provider, call(t, path, src, v, out), contract.Verdict{Lead: "GO_INVALID_INPUT", Exit: contract.ExitUsage}, out)
			})
		}
	}
	if err := os.Symlink(root, filepath.Join(src, "link")); err != nil {
		t.Fatal(err)
	}
	refuse("go fmt", src, out)
}

func TestInvalidProxy(t *testing.T) {
	fake(t, "exit 99")
	for _, entry := range []string{"", "../escape"} {
		src := t.TempDir()
		file, err := os.Create(filepath.Join(src, "proxy.zip"))
		if err != nil {
			t.Fatal(err)
		}
		if entry != "" {
			archive := zip.NewWriter(file)
			if _, err := archive.Create(entry); err != nil {
				t.Fatal(err)
			}
			if err := archive.Close(); err != nil {
				t.Fatal(err)
			}
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(t.TempDir(), "out")
		c := call(t, "go get", src, "example.org/local", out)
		c.Flags = map[string]string{"force": "true"}
		checkVerdict(t, c, contract.Verdict{Lead: "GO_INVALID_INPUT", Exit: contract.ExitUsage})
		if _, err := os.Lstat(out); !os.IsNotExist(err) {
			t.Fatalf("unexpected output: %v", err)
		}
	}
}

func TestMalformedChangedEnvironment(t *testing.T) {
	for _, text := range []string{"", "null", "invalid", "[]", `{"GOOS":1}`} {
		fake(t, "echo '"+text+"'")
		checkVerdict(t, call(t, "go env-changed"), contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime})
	}
}

package client

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func TestPluginPath(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sub", "real"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("sub/real", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	writePlugin := func(parent, content string) {
		t.Helper()
		bin := filepath.Join(parent, "plugin", "bin")
		if err := os.MkdirAll(bin, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, file := range []string{"install", "list-all"} {
			if err := os.WriteFile(filepath.Join(bin, file), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	writePlugin(filepath.Join(root, "sub"), "selected")
	c := provider.Call{Path: "mise install-into", Args: []string{"demo", "1.0.0", root + "/link/../plugin", "out"}}
	if !valid(c) {
		t.Error("rejected plugin reached through a symlink and ..")
	}
	writePlugin(root, "other")
	p := Plan{root: root, program: wrap.Program{Env: environment(root)}}
	if _, issue := p.arguments(t.Context(), c); issue != nil {
		t.Fatal(issue)
	}
	for _, name := range []string{"install", "list-all"} {
		data, err := os.ReadFile(filepath.Join(p.program.Env["MISE_DATA_DIR"], "plugins", "demo", "bin", name))
		if err != nil || string(data) != "selected" {
			t.Errorf("%s: %q, %v", name, data, err)
		}
	}
	c.Args[2] = root + "/missing/../plugin"
	if valid(c) {
		t.Error("accepted nonexistent path component")
	}
}

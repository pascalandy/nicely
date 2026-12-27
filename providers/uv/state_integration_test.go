//go:build uv_integration && linux && amd64

package uv

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Run explicitly with local uv and Python in a network-isolated test environment.
func TestLocalUpdatesAndRuntimeRemoval(t *testing.T) {
	b, err := os.ReadFile("live.json")
	if err != nil {
		t.Fatal(err)
	}
	var plan struct{ Fixtures map[string][]byte }
	if err = json.Unmarshal(b, &plan); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	t.Chdir(root)
	for _, key := range []string{"HOME", "XDG_CACHE_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_BIN_HOME", "UV_CACHE_DIR", "UV_TOOL_DIR", "UV_TOOL_BIN_DIR", "UV_PYTHON_INSTALL_DIR", "UV_PYTHON_BIN_DIR"} {
		t.Setenv(key, filepath.Join(root, key))
	}
	put := func(path string, data []byte) {
		t.Helper()
		if !filepath.IsLocal(path) {
			t.Fatal(path)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for path, data := range plan.Fixtures {
		if !strings.HasSuffix(path, "/") {
			put(path, data)
		}
	}
	run := func(path string, args ...string) map[string]any {
		t.Helper()
		c := provider.Call{Path: path, Args: args, Printer: testPrinter(t), JSON: true, Mode: contract.NonInteractive}
		if path == "uv python uninstall" {
			c.Flags = map[string]string{"force": "true"}
		}
		result := Provider.Handlers[path](t.Context(), c)
		if v := registry(t).Decide(result); v.Exit != contract.ExitOK {
			t.Fatalf("%s: %v", path, v)
		}
		data := result.Data.(map[string]any)
		if c.Flags != nil && data["changed"] != true {
			t.Fatal(path, data)
		}
		return data
	}
	check := func(path string, want bool) {
		t.Helper()
		if _, err := os.Lstat(path); want && err != nil || !want && !os.IsNotExist(err) {
			t.Fatal(path, err)
		}
	}
	for _, tc := range []struct {
		path string
		args []string
	}{
		{"uv pip outdated", []string{"installed-site", "tools"}},
		{"uv outdated", []string{"comparison/simple", "comparison"}},
		{"uv tool outdated", []string{"tool-state"}},
		{"uv tool list", []string{"tool-state"}},
	} {
		if got := run(tc.path, tc.args...); got["count"] != 1 || !strings.Contains(stringJSON(t, got), "fixturetool") {
			t.Fatal(tc.path, got)
		}
	}
	check("tool-state/tools/.lock", false)
	run("uv python uninstall", "3.14", "installed-runtime")
	check("installed-runtime/.ncly-runtime", false)
	check("installed-runtime/python/cpython-3.14.0-linux-x86_64-gnu", false)
}

func stringJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

package atool

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

func printer(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// inFolder starts the test in a new folder with the given files. A name that ends in / is a folder.
func inFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	write(t, files)
	return dir
}

func write(t *testing.T, files map[string]string) {
	t.Helper()
	for name, content := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, "/") {
			continue
		}
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func newCall(t *testing.T, line string, flags map[string]string) provider.Call {
	t.Helper()
	words := strings.Fields(line)
	lists := map[string][]string{}
	if member, ok := flags["member"]; ok {
		flags = maps.Clone(flags)
		delete(flags, "member")
		lists["member"] = strings.Split(member, ",")
	}
	return provider.Call{Path: "atool " + words[0], Args: words[1:], Flags: flags, Lists: lists, JSON: true, Printer: printer(t)}
}

func run(t *testing.T, line string, flags map[string]string) contract.Outcome {
	t.Helper()
	call := newCall(t, line, flags)
	return Provider.Handlers[call.Path](t.Context(), call)
}

// done runs a command that must succeed and gives its data.
func done(t *testing.T, line string, flags map[string]string) map[string]any {
	t.Helper()
	out := run(t, line, flags)
	if len(out.Errors) != 0 {
		t.Fatalf("%s %v: %+v", line, flags, out.Errors)
	}
	return out.Data.(map[string]any)
}

func wants(t *testing.T, got map[string]any, want map[string]any) {
	t.Helper()
	for key, value := range want {
		if got[key] != value {
			t.Errorf("%s = %v (%T), want %v", key, got[key], got[key], value)
		}
	}
}

func refuses(t *testing.T, line string, flags map[string]string, code contract.Code, exit contract.ExitCode) {
	t.Helper()
	out := run(t, line, flags)
	if got := registry(t).Decide(out); got != (contract.Verdict{Lead: code, Exit: exit}) {
		t.Errorf("%s %v: %+v %+v, want %s", line, flags, got, out.Errors, code)
	}
	noStage(t)
}

// noStage checks that no private folder stays behind.
func noStage(t *testing.T) {
	t.Helper()
	if left, _ := filepath.Glob(".ncly-*"); len(left) != 0 {
		t.Errorf("private folders stay: %v", left)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

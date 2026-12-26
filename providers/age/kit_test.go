package age

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/age/client"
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

// inFolder starts the test in a new folder with the given files.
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
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// newCall reads a line such as "encrypt in out --recipient demo --armor".
// A comma in a value stands for a space, because an SSH key holds one.
func newCall(t *testing.T, line string) provider.Call {
	t.Helper()
	words := strings.Fields(line)
	path := "age " + words[0]
	if words = words[1:]; path == "age passphrase" {
		path, words = path+" "+words[0], words[1:]
	}
	call := provider.Call{Path: path, Flags: map[string]string{}, Lists: map[string][]string{}, JSON: true, Printer: printer(t)}
	for i := 0; i < len(words); i++ {
		name, isFlag := strings.CutPrefix(words[i], "--")
		switch {
		case !isFlag:
			call.Args = append(call.Args, words[i])
		case name == "force" || name == "armor" || name == "dry-run":
			call.Flags[name] = "true"
		case name == "recipient" || name == "recipients-file" || name == "identity":
			i++
			call.Lists[name] = append(call.Lists[name], strings.ReplaceAll(words[i], ",", " "))
		default:
			i++
			call.Flags[name] = words[i]
		}
	}
	return call
}

func run(t *testing.T, line string) contract.Outcome {
	t.Helper()
	call := newCall(t, line)
	return Provider.Handlers[call.Path](t.Context(), call)
}

// done runs a command that must succeed, and compares some of its data.
func done(t *testing.T, line string, want map[string]any) {
	t.Helper()
	out := run(t, line)
	if len(out.Errors) != 0 {
		t.Fatalf("%s: %+v", line, out.Errors)
	}
	got := maps.Clone(out.Data.(map[string]any))
	for key, value := range want {
		if got[key] != value {
			t.Errorf("%s: %s = %v (%T), want %v", line, key, got[key], got[key], value)
		}
	}
	noStage(t)
}

func refuses(t *testing.T, line string, code contract.Code, exit contract.ExitCode) {
	t.Helper()
	out := run(t, line)
	if got := registry(t).Decide(out); got != (contract.Verdict{Lead: code, Exit: exit}) {
		t.Errorf("%s: %+v %+v, want %s", line, got, out.Errors, code)
	}
	noStage(t)
}

// refusesTwice expects one code from the run and from its dry run.
func refusesTwice(t *testing.T, line string, code contract.Code) {
	t.Helper()
	exit := contract.ExitUsage
	if code == client.CodePluginMissing || code == client.CodePostQuantumRequired {
		exit = contract.ExitHuman
	}
	refuses(t, line, code, exit)
	refuses(t, line+" --dry-run", code, exit)
}

// noStage checks that no private folder stays behind.
func noStage(t *testing.T) {
	t.Helper()
	if left, _ := filepath.Glob(".ncly-*"); len(left) != 0 {
		t.Errorf("private folders stay: %v", left)
	}
}

func absent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err == nil {
		t.Errorf("%s exists", path)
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

package markitdown

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed live.json
var live []byte

type flags = map[string]string

const table = "| Name | Qty |\n| --- | --- |\n| Apple | 3 |"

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

func write(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// inputs writes the fixtures of the live plan, so both kinds of proof read the same files.
func inputs(t *testing.T) func(string) string {
	t.Helper()
	var plan struct{ Fixtures map[string][]byte }
	if err := json.Unmarshal(live, &plan); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, data := range plan.Fixtures {
		write(t, filepath.Join(dir, name), string(data))
	}
	return func(name string) string { return filepath.Join(dir, name) }
}

// fake installs a markitdown that finds its output path in $out, saves its arguments, and then runs script.
func fake(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	saved := filepath.Join(bin, "args")
	head := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'markitdown 0.1.10'; exit 0; fi\nout=${1#--output=}\nprintf '%s\\n' \"$@\" > '" + saved + "'\n"
	//nolint:gosec // The test runs this file.
	if err := os.WriteFile(filepath.Join(bin, "markitdown"), []byte(head+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return saved
}

func says(t *testing.T, text string) string {
	t.Helper()
	return "/bin/cat '" + write(t, filepath.Join(t.TempDir(), "answer"), text) + "' > \"$out\"\n"
}

func fails(text string) string { return "echo '" + text + "' >&2\nexit 1\n" }

func run(t *testing.T, path string, args []string, f flags) contract.Outcome {
	t.Helper()
	return handle(t.Context(), provider.Call{Path: "markitdown " + path, Args: args, Flags: f, JSON: true, Stdin: strings.NewReader(""), Printer: printer(t)})
}

func expect(t *testing.T, out contract.Outcome, code contract.Code, exit contract.ExitCode) {
	t.Helper()
	if got := registry(t).Decide(out); got.Lead != code || got.Exit != exit {
		t.Fatalf("got %+v from %+v, want %s and %d", got, out, code, exit)
	}
}

func absent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s exists: %v", path, err)
	}
}

func data(t *testing.T, out contract.Outcome) fields {
	t.Helper()
	if len(out.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", out.Errors)
	}
	return out.Data.(fields)
}

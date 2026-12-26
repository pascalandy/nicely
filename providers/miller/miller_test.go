package miller

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/miller/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

type flags = map[string]string

func testPrinter(t *testing.T) *i18n.Printer {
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

func parsed(t *testing.T) contract.Manifest {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// changed is the body of a fake whose file reads back with another value.
const changed = "changed"

// fake puts an mlr on PATH that answers the version probe, prints a clean syntax tree, then runs body.
// It answers a read of the written files with the number of each file, as in the copies.
func fake(t *testing.T, body string) {
	t.Helper()
	bin, back := t.TempDir(), "$n"
	if body == changed {
		body, back = teeFile+`if [ -n "$wrote" ]; then echo '{"a":1}'; exit 0; fi
`+parts, "other"
	}
	body = `case "$*" in *--no-auto-unflatten*) n=0; for a; do if [ "$a" = --from ]; then n=$((n+1)); echo "{\"file\":\"$n\",\"record\":{\"a\":\"` + back + `\"}}"; fi; done; exit 0;; esac
prev=; for a; do
if [ "$prev" = --jvquoteall ] && [ "$a" != --folder ]; then echo '{"a":"1"}' > "$a"; fi
prev=$a; done
` + body
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo mlr 6.25.0; exit 0; fi\n" +
		"for a; do if [ \"$a\" = -X ]; then " + treeOr("printf 'DSL EXPRESSION:\\nx\\n\\nAST:\\n[nt:StatementBlock]\\n'") + "; exit 0; fi; done\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "mlr"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func treeOr(clean string) string {
	return `if [ -n "$FAKE_TREE" ]; then eval "$FAKE_TREE"; else ` + clean + "; fi"
}

func put(t *testing.T, dir, name, text string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newCall(t *testing.T, verb string, f flags, args ...string) provider.Call {
	t.Helper()
	return provider.Call{Path: "miller " + verb, Args: args, Flags: f, Printer: testPrinter(t)}
}

func run(t *testing.T, call provider.Call) (contract.Verdict, map[string]any) {
	t.Helper()
	call.JSON = true
	out := Provider.Handlers[call.Path](t.Context(), call)
	data, _ := out.Data.(map[string]any)
	return parsed(t).Registry().Decide(out), data
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

// TestManifestMatchesTable checks that each declared flag reaches the client, and each flag of the client is declared.
func TestManifestMatchesTable(t *testing.T) {
	m := parsed(t)
	for _, verb := range client.Verbs() {
		c, found := m.Command("miller " + verb.Name)
		if !found {
			t.Fatalf("%s has no command", verb.Name)
		}
		var declared, known []string
		for _, f := range c.Flags {
			if !slices.Contains([]string{"from", "to", "output", "force"}, f.Name) {
				declared = append(declared, f.Name)
			}
		}
		for _, line := range verb.Flags {
			name, _, _ := strings.Cut(line, " ")
			known = append(known, name)
		}
		if !slices.Equal(declared, known) {
			t.Errorf("%s: the manifest has %v, the table has %v", verb.Name, declared, known)
		}
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	in := put(t, dir, "in.csv", "a\n1\n")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for verb, f := range map[string]flags{"cat": {"output": filepath.Join(dir, "out.csv")}, "split": {"size": "1", "output-dir": dir}, "hex": {"output": filepath.Join(dir, "o")}} {
		providertest.Refuses(t, Provider, newCall(t, verb, f, in), want, dir)
	}
	if got, _ := run(t, newCall(t, "check", nil, in)); got != want {
		t.Errorf("check: %+v", got)
	}
	if got, _ := run(t, newCall(t, "split", flags{"size": "1", "output-dir": filepath.Join(dir, "none")}, in)); got != want {
		t.Errorf("split: %+v", got)
	}
	// Another reason to refuse the call never hides the missing program.
	for name, c := range map[string]struct {
		f    flags
		path string
	}{
		"no input": {flags{}, filepath.Join(dir, "none.csv")},
		"occupied": {flags{"output": put(t, dir, "old.csv", "a\n1\n")}, in},
		"input":    {flags{"output": in, "force": "true"}, in},
		"format":   {flags{"output": filepath.Join(dir, "out.nope")}, in},
	} {
		if got, _ := run(t, newCall(t, "cat", c.f, c.path)); got != want {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// TestOutputConflict changes the destination while the authorized run works, by a new file or in place.
func TestOutputConflict(t *testing.T) {
	for _, change := range []string{"/bin/mv '%s' '%s'", "/bin/cat '%s' > '%s'"} {
		dir := t.TempDir()
		in, out, other := put(t, dir, "in.csv", "a\n1\n"), put(t, dir, "out.csv", "old\n"), put(t, dir, "other", "other writer\n")
		fake(t, fmt.Sprintf(change, other, out)+"; echo a; echo 1")
		got, _ := run(t, newCall(t, "cat", flags{"output": out, "force": "true"}, in))
		if got != (contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}) {
			t.Fatalf("%s: got %+v", change, got)
		}
		if text, err := os.ReadFile(out); err != nil || string(text) != "other writer\n" {
			t.Fatalf("destination changed: %q, %v", text, err)
		}
	}
}

func TestCancellation(t *testing.T) {
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		for _, output := range []string{"", "out.csv"} {
			t.Run(signal.String()+output, func(t *testing.T) {
				dir := t.TempDir()
				in := put(t, dir, "in.csv", "a\n1\n")
				f := flags{}
				if output != "" {
					f["output"] = filepath.Join(dir, output)
				}
				marker := filepath.Join(t.TempDir(), "started")
				fake(t, ": > '"+marker+"'\nexec /bin/sleep 5")
				call := newCall(t, "cat", f, in)
				call.JSON = true
				providertest.Cancels(t, parsed(t).Registry(), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
					return Provider.Handlers[call.Path](ctx, call)
				})
			})
		}
	}
}

// TestAnswers checks the data of an answer, and the text that a person reads.
func TestAnswers(t *testing.T) {
	fake(t, `echo '{"n": 1.50, "s": "x"}'`)
	in := put(t, t.TempDir(), "in.csv", "a\n1\n")
	_, data := run(t, newCall(t, "cat", nil, in))
	text, err := json.Marshal(data["records"])
	if err != nil || string(text) != `[{"n":1.50,"s":"x"}]` || data["count"] != 1 || data["written"] != false {
		t.Errorf("records %s, data %v, %v", text, data, err)
	}
	var human strings.Builder
	call := newCall(t, "cat", nil, in)
	call.Stdout = &human
	Provider.Handlers[call.Path](t.Context(), call)
	if human.String() != "{\"n\": 1.50, \"s\": \"x\"}\n" {
		t.Errorf("text %q", human.String())
	}
	fake(t, `echo "mlr: warning: empty-string key at record 1" >&2`)
	if v, data := run(t, newCall(t, "check", nil, in)); v.Exit != 0 || data["finding_count"] != 1 {
		t.Errorf("check: %+v %v", v, data)
	}
}

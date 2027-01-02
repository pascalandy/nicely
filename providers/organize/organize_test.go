package organize

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T, script string) (provider.Call, contract.Registry, string) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	bin := t.TempDir()
	write := func(name, content string, perm os.FileMode) {
		t.Helper()
		if err := os.WriteFile(name, []byte(content), perm); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir("inbox", 0o700); err != nil {
		t.Fatal(err)
	}
	write("inbox/a.txt", "alpha", 0o600)
	write("rules.yaml", "rules: [{locations: [.], actions: [{rename: new.txt}]}]\n", 0o600)
	write(filepath.Join(bin, "organize"), "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'organize v3.4.0'; exit 0; fi\n"+script+"\n", 0o700)
	t.Setenv("PATH", bin)
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{
		Path:    "organize run",
		Args:    []string{"rules.yaml", "inbox"},
		Flags:   map[string]string{},
		Printer: bundle.Printer("en"),
		JSON:    true,
		Mode:    contract.NonInteractive,
	}, m.Registry(), dir
}

func verdict(r contract.Registry, out contract.Outcome) contract.Verdict {
	return r.Finish(out, func(code contract.Code) contract.Problem { return contract.Problem{Code: code} }).Verdict
}

func assertUnchanged(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("%s = %q (%v), want %q", path, string(got), err, want)
	}
}

func TestCancellation(t *testing.T) {
	for signal, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		marker := filepath.Join(t.TempDir(), "marker")
		call, registry, dir := setup(t, `: > "$MARKER"; exec /bin/sleep 60`)
		t.Setenv("MARKER", marker)
		providertest.Cancels(t, registry, providertest.CancelCase{
			Marker: marker, Signal: signal, Want: want, Paths: []string{dir},
		}, func(ctx context.Context) contract.Outcome { return handle(ctx, call) })
	}
}

func TestMissingPrereqAllModes(t *testing.T) {
	call, registry, dir := setup(t, "exit 1")
	t.Setenv("PATH", "")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	providertest.Refuses(t, Provider, call, want, dir)

	for _, dry := range []bool{false, true} {
		for _, jsonMode := range []bool{true, false} {
			c := call
			c.JSON = jsonMode
			c.Flags = map[string]string{}
			if dry {
				c.Flags["dry-run"] = "true"
			}
			var outBuf bytes.Buffer
			c.Stdout = &outBuf
			got := verdict(registry, handle(t.Context(), c))
			if got != want {
				t.Fatalf("dry=%v json=%v: got %+v, want %+v", dry, jsonMode, got, want)
			}
			if outBuf.Len() != 0 {
				t.Fatalf("dry=%v json=%v: unexpected stdout %q", dry, jsonMode, outBuf.String())
			}
			assertUnchanged(t, "inbox/a.txt", "alpha")
		}
	}
}

func TestConfirmationRequiredBothModes(t *testing.T) {
	const okCheck = `if [ "$1" = check ]; then echo 'No problems found in rules.yaml'; exit 0; fi; exit 99`
	call, registry, _ := setup(t, okCheck)
	want := contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}
	for _, jsonMode := range []bool{true, false} {
		c := call
		c.JSON = jsonMode
		c.Flags = map[string]string{}
		var outBuf bytes.Buffer
		c.Stdout = &outBuf
		got := verdict(registry, handle(t.Context(), c))
		if got != want {
			t.Fatalf("json=%v: got %+v, want %+v", jsonMode, got, want)
		}
		if outBuf.Len() != 0 {
			t.Fatalf("json=%v: unexpected stdout %q", jsonMode, outBuf.String())
		}
		assertUnchanged(t, "inbox/a.txt", "alpha")
	}
}

func TestModesAndHumanStdout(t *testing.T) {
	const script = `case "$1" in
check) echo 'No problems found in rules.yaml' ;;
show) printf 'rules:\n    - locations:\n        - .\n      actions:\n        - rename: new.txt\n' ;;
list) printf '┏━━━━━━━━┳━━━━━━┓\n┃ Config ┃ Path ┃\n┡━━━━━━━━╇━━━━━━┩\n└────────┴──────┘\n' ;;
sim) printf '{"type":"START","simulate":true}\n{"type":"MSG","rule_nr":0,"sender":"rename","path":"a.txt","msg":"Renaming to new.txt"}\n{"type":"REPORT","success_count":1,"error_count":0}\n' ;;
run) printf '{"type":"START","simulate":false}\n{"type":"MSG","rule_nr":0,"sender":"rename","path":"a.txt","msg":"Renaming to new.txt"}\n{"type":"REPORT","success_count":1,"error_count":0}\n' ;;
*) exit 2 ;;
esac`
	base, _, _ := setup(t, script)
	cases := []struct {
		name     string
		path     string
		args     []string
		flags    map[string]string
		wantText string
	}{
		{"check", "organize check", []string{"rules.yaml"}, map[string]string{}, "1 result\n"},
		{"show", "organize show", []string{"rules.yaml"}, map[string]string{}, "1 result\nrules:\n"},
		{"list", "organize list", nil, map[string]string{}, "0 results\n"},
		{"sim", "organize sim", []string{"rules.yaml", "inbox"}, map[string]string{}, "1 result\na.txt: Renaming to new.txt\n"},
		{"run", "organize run", []string{"rules.yaml", "inbox"}, map[string]string{"force": "true"}, "1 result\na.txt: Renaming to new.txt\n"},
		{"dry-run", "organize run", []string{"rules.yaml", "inbox"}, map[string]string{"dry-run": "true"}, "Would apply the rules in \"inbox\"\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, jsonMode := range []bool{true, false} {
				c := base
				c.Path, c.Args, c.Flags, c.JSON = tc.path, tc.args, tc.flags, jsonMode
				var buf bytes.Buffer
				c.Stdout = &buf
				out := handle(t.Context(), c)
				if len(out.Errors) != 0 {
					t.Fatalf("json=%v: unexpected errors %+v", jsonMode, out.Errors)
				}
				if jsonMode {
					if buf.Len() != 0 {
						t.Fatalf("json mode wrote stdout %q", buf.String())
					}
					continue
				}
				if !strings.HasPrefix(buf.String(), tc.wantText) || strings.HasSuffix(buf.String(), "\n\n") {
					t.Fatalf("human stdout = %q, want prefix %q without trailing blank line", buf.String(), tc.wantText)
				}
			}
		})
	}
}

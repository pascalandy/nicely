package numbat

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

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

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func fake(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'numbat 1.24.0'; exit 0; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "numbat"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	for path := range Provider.Handlers {
		for _, jsonMode := range []bool{true, false} {
			out := handle(t.Context(), provider.Call{Path: path, Args: []string{"1"}, JSON: jsonMode, Printer: testPrinter(t)})
			if v := registry(t).Decide(out); v.Lead != contract.PrereqMissing || v.Exit != 78 {
				t.Fatalf("%s: %+v", path, v)
			}
		}
	}
}

func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, job, arg, body string
		code                 contract.Code
		exit                 contract.ExitCode
	}{
		{"parse", "evaluate", "2+", "echo 'error: while parsing' >&2; exit 1", "NUMBAT_INVALID_CODE", 2},
		{"type", "evaluate", "1 m + 2 s", "echo 'error: while type checking' >&2; exit 1", "NUMBAT_INVALID_CODE", 2},
		{"division", "evaluate", "1/0", "echo 'error: runtime error' >&2; exit 1", "NUMBAT_INVALID_CODE", 2},
		{"module", "evaluate", "use bad", "echo 'error: while resolving imports in' >&2; exit 1", "NUMBAT_INVALID_CODE", 2},
		{"assertion", "evaluate", "assert(false)", "echo 'error: Assertion failed' >&2; exit 1", "NUMBAT_INVALID_CODE", 2},
		{"constraints", "evaluate", "a+b", "echo 'error: Could not solve the following constraints:' >&2; exit 1", "NUMBAT_INVALID_CODE", 2},
		{"unknown", "evaluate", "1", "exit 1", contract.Runtime, 1},
		{"truncated", "evaluate", "1", "printf 1", contract.Runtime, 1},
		{"binary", "evaluate", "1", "printf '\\377\\n'", contract.Runtime, 1},
		{"empty", "evaluate", " ", "exit 9", contract.UsageInvalid, 2},
		{"missing", "run", "absent/../script", "exit 9", contract.UsageInvalid, 2},
		{"no config", "defaults", "", ":", contract.Runtime, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.body)
			for _, jsonMode := range []bool{true, false} {
				out := handle(t.Context(), provider.Call{Path: "numbat " + tc.job, Args: []string{tc.arg}, Printer: testPrinter(t), JSON: jsonMode})
				if v := registry(t).Decide(out); v.Lead != tc.code || v.Exit != tc.exit {
					t.Fatalf("got %+v, %+v", v, out)
				}
			}
		})
	}
}

func TestEvaluate(t *testing.T) {
	fake(t, `[ "$6" = "--expression=-2" ] && [ "$7" = "--expression=3" ] || exit 9
/usr/bin/grep -q never "$XDG_CONFIG_HOME/numbat/config.toml" || exit 8
echo 3`)
	for _, jsonMode := range []bool{true, false} {
		var buf bytes.Buffer
		out := handle(t.Context(), provider.Call{Path: "numbat evaluate", Args: []string{"-2"}, Lists: map[string][]string{"then": {"3"}}, Printer: testPrinter(t), JSON: jsonMode, Stdout: &buf})
		data, _ := out.Data.(map[string]any)
		if data["number"] != float64(3) || data["output"] != "3" || buf.String() != map[bool]string{true: "", false: "3\n"}[jsonMode] {
			t.Fatalf("%+v %q", out, buf.String())
		}
	}
}

func TestScript(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("-trip.nbt", []byte("2 km -> m"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "sym"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("real/trip.nbt", []byte("2 km -> m"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, `[ "$6" = -- ] && [ "$8" = --generate-config ] || exit 3
case "$7" in ./-trip.nbt|sym/../trip.nbt) echo '2000 m';; *) exit 4;; esac`)
	for _, path := range []string{"-trip.nbt", "sym/../trip.nbt"} {
		for _, mode := range []bool{false, true} {
			out := handle(t.Context(), provider.Call{Path: "numbat run", Args: []string{path}, Lists: map[string][]string{"arg": {"--generate-config"}}, Printer: testPrinter(t), JSON: mode})
			data, _ := out.Data.(map[string]any)
			if data["output"] != "2000 m" || data["number"] != nil {
				t.Fatal(out)
			}
		}
	}
}

func TestInvalidEncoding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.nbt")
	if err := os.WriteFile(path, []byte{0xff}, 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, `echo "Could not load source file '$7': stream did not contain valid UTF-8" >&2; exit 1`)
	for _, mode := range []bool{false, true} {
		out := handle(t.Context(), provider.Call{Path: "numbat run", Args: []string{path}, Printer: testPrinter(t), JSON: mode})
		if v := registry(t).Decide(out); v.Lead != "NUMBAT_INVALID_CODE" || v.Exit != 2 {
			t.Fatal(v)
		}
	}
}

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	fake(t, ": > '"+started+"'; exec /bin/sleep 10")
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		_ = os.Remove(started)
		printer := testPrinter(t)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: started, Signal: tc.signal, Want: tc.want},
			func(ctx context.Context) contract.Outcome {
				return handle(ctx, provider.Call{Path: "numbat evaluate", Args: []string{"1 + 3"}, JSON: true, Printer: printer})
			})
	}
}

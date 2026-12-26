package ripgrepall

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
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

func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	for name, v := range map[string]string{"rga": "0.10.10", "rg": "16.0.0", "ffmpeg": "9.1", "ffprobe": "9.1", "pandoc": "3.11", "pdftotext": "26.12.0"} {
		probe := "#!/bin/sh\ncase \"$1\" in --version|-v|-version) echo " + name + " " + v + "; exit 0;; esac\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(probe+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
}

func TestCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	call := provider.Call{Path: "ripgrepall search", Args: []string{"alpha", dir}, Printer: testPrinter(t)}
	t.Setenv("PATH", "")
	refuses(t, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman})
	for _, script := range []string{"exit 3", "echo '{}'", "echo '{'", "echo 'oops' >&2; exit 1"} {
		fake(t, script)
		refuses(t, call, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime})
	}
	fake(t, "echo 'rg: regex parse error:' >&2; exit 2")
	want := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	refuses(t, call, want)
	fake(t, "exit 3")
	call.Args[1] = dir + "/missing/.."
	refuses(t, call, want)
}

func TestPaths(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"-notes", "real/notes"} {
		if err := os.WriteFile(name, []byte("abc"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fake(t, `for last do :; done
case "$last" in ./-notes|link/../notes) printf '%s\0002\n' "$last";; *) exit 3;; esac`)
	for _, path := range []string{"-notes", "link/../notes"} {
		for _, jsonMode := range []bool{true, false} {
			var out bytes.Buffer
			call := provider.Call{Path: "ripgrepall count", Printer: testPrinter(t), Args: []string{"a", path}, Stdout: &out, JSON: jsonMode}
			result := handle(t.Context(), call)
			if len(result.Errors) > 0 || result.Data.(map[string]any)["count"] != 2 || strings.Contains(out.String(), "Total: 2") == jsonMode {
				t.Fatalf("%+v %q", result, out.String())
			}
		}
	}
}

func TestCancellation(t *testing.T) {
	kept := filepath.Join(t.TempDir(), "kept")
	marker := filepath.Join(t.TempDir(), "started")
	if err := os.WriteFile(kept, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		t.Run(tc.signal.String(), func(t *testing.T) {
			_ = os.Remove(marker)
			fake(t, `: > "`+marker+`"
exec /bin/sleep 10
`)
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{kept}}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers["ripgrepall adapters"](ctx, provider.Call{Path: "ripgrepall adapters", JSON: true, Printer: testPrinter(t)})
			})
		})
	}
}

// Read-only commands have no dry run, so check both output modes directly.
func refuses(t *testing.T, call provider.Call, want contract.Verdict) {
	t.Helper()
	for _, mode := range []bool{true, false} {
		call.JSON = mode
		if got := registry(t).Decide(handle(t.Context(), call)); got != want {
			t.Fatalf("got %+v want %+v", got, want)
		}
	}
}

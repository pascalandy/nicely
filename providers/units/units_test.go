package units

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

func testCall(t *testing.T) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	b, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "units convert", Args: []string{"2m", "cm"}, Printer: b.Printer("en")}
}

func fake(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'GNU Units version 2.27'; exit; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "units"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"UNITSFILE", "MYUNITSFILE", "UNITS_SYSTEM", "UNITS_ENGLISH", "PAGER"} {
		t.Setenv(key, "unexpected")
	}
	fake(t, `test -z "$UNITSFILE$MYUNITSFILE$UNITS_SYSTEM$UNITS_ENGLISH$PAGER" || exit 3
test "$*" = "-f  -H  -q --compact -1 -- 2m cm" || exit 4
echo 200`)
	call := testCall(t)
	var buf bytes.Buffer
	call.Stdout = &buf
	for _, json := range []bool{false, true} {
		call.JSON = json
		out := run(t.Context(), call)
		if len(out.Errors) != 0 || out.Data.(map[string]any)["value"] != float64(200) {
			t.Fatalf("%+v", out)
		}
	}
	if buf.String() != "200\n" {
		t.Fatal(buf.String())
	}
}

func TestRefusals(t *testing.T) {
	call := testCall(t)
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	refuses := func(want contract.Verdict) {
		t.Helper()
		for _, json := range []bool{false, true} {
			call.JSON = json
			out := run(t.Context(), call)
			if got := m.Registry().Decide(out); got.Lead != want.Lead || got.Exit != want.Exit {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		}
	}
	t.Setenv("PATH", t.TempDir())
	refuses(contract.Verdict{Lead: contract.PrereqMissing, Exit: 78})
	for _, body := range []string{"echo nonsense", "echo inf", "printf 200", "exit 9", "echo '1;bad'"} {
		fake(t, body)
		refuses(contract.Verdict{Lead: contract.Runtime, Exit: 1})
	}
	fake(t, "echo 'conformability error'; exit 1")
	refuses(contract.Verdict{Lead: contract.UsageInvalid, Exit: 2})
}

func TestCancels(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		marker := filepath.Join(t.TempDir(), "started")
		fake(t, ": > '"+marker+"'; exec /bin/sleep 10")
		call := testCall(t)
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{t.TempDir()}}, func(ctx context.Context) contract.Outcome { return run(ctx, call) })
	}
}

func TestInstalledFiles(t *testing.T) {
	call := testCall(t)
	call.Path = "units file"
	call.Args = nil
	call.JSON = true
	for _, path := range []string{"/usr/share/units/definitions.units", "/usr/local/share/units/definitions.units"} {
		fake(t, "test \"$*\" = '-f  -H  -q --compact -1 --unitsfile --' || exit 4\necho "+path)
		out := run(t.Context(), call)
		if len(out.Errors) > 0 || out.Data.(map[string]any)["path"] != path {
			t.Fatalf("%+v", out)
		}
	}
}

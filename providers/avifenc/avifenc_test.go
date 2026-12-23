package avifenc

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/avifenc/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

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

// pngFixture is the PNG signature, which is enough for the fake program to read as an input file.
func pngFixture() []byte {
	return []byte("\x89PNG\r\n\x1a\n")
}

func installFakeAVIFENC(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "avifenc"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestRefusesAndMissingPrerequisite(t *testing.T) {
	dir := t.TempDir()
	missing := provider.Call{Path: "avifenc encode", Args: []string{filepath.Join(dir, "missing.png"), filepath.Join(dir, "out.avif")}, Printer: printer(t)}
	providertest.Refuses(t, Provider, missing, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)

	in := filepath.Join(dir, "sample.png")
	if err := os.WriteFile(in, pngFixture(), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	call := provider.Call{Path: "avifenc encode", Args: []string{in, filepath.Join(dir, "out.avif")}, Printer: printer(t)}
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
}

func TestDeclaredOwnCodesOffline(t *testing.T) {
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	p := printer(t)
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.bin")
	if err := os.WriteFile(bad, []byte("not an image"), 0o600); err != nil {
		t.Fatal(err)
	}
	installFakeAVIFENC(t, `if [ "$1" = "--version" ]; then echo "Version: 1.4.2"; exit 0; fi
echo "Couldn't read unknown file $2" >&2; exit 1`)

	t.Run("AVIFENC_INVALID_MEDIA on encode", func(t *testing.T) {
		out := encode(t.Context(), provider.Call{
			Path: "avifenc encode", Args: []string{bad, filepath.Join(dir, "out.avif")}, JSON: true, Printer: p,
		})
		if v := reg.Decide(out); v.Lead != "AVIFENC_INVALID_MEDIA" || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("AVIFENC_INVALID_GRID maps to exit 2", func(t *testing.T) {
		out := failure(provider.Call{Printer: p}, &client.InvalidGridError{Grid: "4x4"})
		if v := reg.Decide(out); v.Lead != "AVIFENC_INVALID_GRID" || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("AVIFENC_OUTPUT_CONFLICT maps to exit 1", func(t *testing.T) {
		out := failure(provider.Call{Printer: p}, &client.ConflictError{Path: filepath.Join(dir, "out.avif")})
		if v := reg.Decide(out); v.Lead != "AVIFENC_OUTPUT_CONFLICT" || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})
}

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "sample.png")
	if err := os.WriteFile(in, pngFixture(), 0o600); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "started")
	installFakeAVIFENC(t, "if [ \"$1\" = \"--version\" ]; then echo 'Version: 1.4.2'; exit 0; fi\n: > '"+marker+"'\nexec /bin/sleep 10\n")
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		signal syscall.Signal
		want   contract.Verdict
	}{{"interrupt", syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}}, {"terminate", syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}}} {
		t.Run(tc.name, func(t *testing.T) {
			_ = os.Remove(marker)
			providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{in}}, func(ctx context.Context) contract.Outcome {
				call := provider.Call{Path: "avifenc encode", JSON: true, Printer: printer(t)}
				_, err := (client.Client{Manifest: Provider.Manifest}).Convert(ctx, call, client.Request{Mode: client.Still, Inputs: []string{in}, Output: filepath.Join(dir, "out-"+tc.name+".avif")})
				var wrapped *client.WrapError
				if errors.As(err, &wrapped) {
					return wrapped.Outcome
				}
				return contract.Outcome{Errors: []contract.Problem{{Code: contract.Runtime, Message: "unexpected"}}}
			})
		})
	}
}

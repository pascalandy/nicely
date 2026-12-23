package lame

import (
	"context"
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/lame/client"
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

func wavFixture() []byte {
	b := make([]byte, 44+8)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:8], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:20], 16)
	binary.LittleEndian.PutUint16(b[20:22], 1)
	binary.LittleEndian.PutUint16(b[22:24], 1)
	binary.LittleEndian.PutUint32(b[24:28], 22050)
	binary.LittleEndian.PutUint32(b[28:32], 44100)
	binary.LittleEndian.PutUint16(b[32:34], 2)
	binary.LittleEndian.PutUint16(b[34:36], 16)
	copy(b[36:40], "data")
	binary.LittleEndian.PutUint32(b[40:44], 8)
	return b
}

func installFakeLAME(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "lame"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestRefusesAndMissingPrerequisite(t *testing.T) {
	dir := t.TempDir()
	missing := provider.Call{Path: "lame encode", Args: []string{filepath.Join(dir, "missing.wav"), filepath.Join(dir, "out.mp3")}, Printer: printer(t)}
	providertest.Refuses(t, Provider, missing, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)

	in := filepath.Join(dir, "sample.wav")
	if err := os.WriteFile(in, wavFixture(), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	call := provider.Call{Path: "lame encode", Args: []string{in, filepath.Join(dir, "out.mp3")}, Printer: printer(t)}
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
	if err := os.WriteFile(bad, []byte("not audio data"), 0o600); err != nil {
		t.Fatal(err)
	}
	installFakeLAME(t, `if [ "$1" = "--version" ]; then echo "LAME 64bits version 4.0"; exit 0; fi
echo "Can't init infile '$2'" >&2; exit 255`)

	t.Run("LAME_INVALID_MEDIA on encode", func(t *testing.T) {
		out := encode(t.Context(), provider.Call{
			Path: "lame encode", Args: []string{bad, filepath.Join(dir, "out.mp3")}, JSON: true, Printer: p,
		})
		if v := reg.Decide(out); v.Lead != "LAME_INVALID_MEDIA" || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("LAME_INVALID_MEDIA on decode", func(t *testing.T) {
		out := decode(t.Context(), provider.Call{
			Path: "lame decode", Args: []string{bad, filepath.Join(dir, "out.wav")}, JSON: true, Printer: p,
		})
		if v := reg.Decide(out); v.Lead != "LAME_INVALID_MEDIA" || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("LAME_OUTPUT_CONFLICT maps to exit 1", func(t *testing.T) {
		out := failure(provider.Call{Printer: p}, &client.ConflictError{Path: filepath.Join(dir, "out.mp3")})
		if v := reg.Decide(out); v.Lead != "LAME_OUTPUT_CONFLICT" || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})
}

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "sample.wav")
	if err := os.WriteFile(in, wavFixture(), 0o600); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "started")
	installFakeLAME(t, "if [ \"$1\" = \"--version\" ]; then echo 'LAME 64bits version 4.0'; exit 0; fi\n: > '"+marker+"'\nexec /bin/sleep 10\n")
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
				call := provider.Call{Path: "lame encode", JSON: true, Printer: printer(t)}
				_, err := (client.Client{Manifest: Provider.Manifest}).Convert(ctx, call, client.Request{Input: in, Output: filepath.Join(dir, "out-"+tc.name+".mp3")})
				var wrapped *client.WrapError
				if errors.As(err, &wrapped) {
					return wrapped.Outcome
				}
				return contract.Outcome{Errors: []contract.Problem{{Code: contract.Runtime, Message: "unexpected"}}}
			})
		})
	}
}

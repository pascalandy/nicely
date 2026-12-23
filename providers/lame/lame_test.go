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

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "sample.wav")
	if err := os.WriteFile(in, wavFixture(), 0o600); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "started")
	bin := t.TempDir()
	fake := filepath.Join(bin, "lame")
	script := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo 'LAME 64bits version 4.0'; exit 0; fi\n: > '" + marker + "'\nexec /bin/sleep 10\n"
	if err := os.WriteFile(fake, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	manifest, err := contract.ParseManifest(Provider.Manifest, "")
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
			providertest.Cancels(t, manifest.Registry(), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{in}}, func(ctx context.Context) contract.Outcome {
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

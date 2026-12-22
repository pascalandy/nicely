package client_test

import (
	"compress/gzip"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	gzipprov "github.com/pascalandy/nicely/providers/gzip"
	"github.com/pascalandy/nicely/providers/gzip/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(gzipprov.Provider.Locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func testRegistry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(gzipprov.Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func installFake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gzip"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestCancellationViaSDKHelper(t *testing.T) {
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(sample, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "started")
	installFake(t, `if [ "$1" = "--version" ]; then echo "gzip 1.15"; exit 0; fi
: > "`+marker+`"
exec /bin/sleep 10
`)
	reg := testRegistry(t)
	printer := testPrinter(t)
	c := client.Client{Manifest: gzipprov.Provider.Manifest}

	for _, tc := range []struct {
		name string
		sig  syscall.Signal
		want contract.Verdict
	}{
		{"sigint", syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{"sigterm", syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_ = os.Remove(marker)
			providertest.Cancels(t, reg, providertest.CancelCase{
				Marker: marker,
				Signal: tc.sig,
				Want:   tc.want,
				Paths:  []string{sample},
			}, func(ctx context.Context) contract.Outcome {
				call := provider.Call{Path: "gzip compress", JSON: true, Printer: printer}
				_, err := c.Compress(ctx, call, client.CompressRequest{
					Input: sample, Output: filepath.Join(dir, "out-"+tc.name+".gz"), Level: 6,
				})
				var wrapped *client.WrapOutcomeError
				if errors.As(err, &wrapped) {
					return wrapped.Outcome
				}
				return contract.Outcome{Errors: []contract.Problem{{Code: contract.Runtime, Message: "unexpected"}}}
			})
		})
	}
}

func TestTruncatedOutputRejectedEvenOnExitZero(t *testing.T) {
	installFake(t, `if [ "$1" = "--version" ]; then echo "gzip 1.15"; exit 0; fi
printf '\x1f\x8b\x08\x00trunc'
exit 0
`)
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.txt")
	outPath := filepath.Join(dir, "out.gz")
	if err := os.WriteFile(sample, []byte("important data"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := client.Client{Manifest: gzipprov.Provider.Manifest}
	call := provider.Call{Path: "gzip compress", JSON: true, Printer: testPrinter(t)}
	if _, err := c.Compress(t.Context(), call, client.CompressRequest{Input: sample, Output: outPath, Level: 6}); err == nil {
		t.Fatal("accepted truncated gzip stream on exit 0")
	}
	if _, err := os.Lstat(outPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("published truncated file: %v", err)
	}
}

func TestCompressVerifyAndListParsing(t *testing.T) {
	dir := t.TempDir()
	sample := filepath.Join(dir, "-dash.txt")
	payload := []byte("hello nicely gzip\n")
	if err := os.WriteFile(sample, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	validGZ := filepath.Join(dir, "valid.gz")
	f, err := os.Create(validGZ)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	if _, err := gw.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	installFake(t, `if [ "$1" = "--version" ]; then echo "gzip 1.15"; exit 0; fi
if [ "$1" = "-l" ]; then
  printf "         compressed        uncompressed  ratio uncompressed_name\n                 55                  18  -5.6%% sample.txt\n"
  exit 0
fi
/bin/cat "`+validGZ+`"
exit 0
`)
	c := client.Client{Manifest: gzipprov.Provider.Manifest}
	printer := testPrinter(t)
	outPath := filepath.Join(dir, "out.gz")
	res, err := c.Compress(t.Context(), provider.Call{Path: "gzip compress", JSON: true, Printer: printer}, client.CompressRequest{
		Input: sample, Output: outPath, Level: 9, NoName: true, Rsyncable: true,
	})
	if err != nil || res.BytesWritten <= 0 {
		t.Fatalf("compress failed: %+v %v", res, err)
	}
	listed, err := c.List(t.Context(), provider.Call{Path: "gzip list", JSON: true, Printer: printer}, validGZ)
	if err != nil || listed.CompressedBytes != 55 || listed.UncompressedBytes != 18 || listed.UncompressedName != "sample.txt" {
		t.Fatalf("list failed: %+v %v", listed, err)
	}
}

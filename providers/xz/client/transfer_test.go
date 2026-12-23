package client

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestVerifyMagicPrefix(t *testing.T) {
	if err := verifyMagicPrefix(bytes.NewReader(append([]byte{}, xzMagic...))); err != nil {
		t.Fatalf("valid magic failed: %v", err)
	}
	if err := verifyMagicPrefix(bytes.NewReader([]byte{0x00, 0x01, 0x02, 0x03, 0x04, 0x05})); err == nil {
		t.Fatal("expected error for invalid magic")
	}
	if err := verifyMagicPrefix(bytes.NewReader([]byte{0xfd, 0x37})); err == nil {
		t.Fatal("expected error for truncated header")
	}
}

func TestDecompressTruncatedExitZeroKeepsOccupied(t *testing.T) {
	installFakeXZ(t, `
if [ "$1" = "--version" ]; then echo "xz (XZ Utils) 5.8.4"; exit 0; fi
if [ "$1" = "--robot" ]; then
  printf "name\t%s\nfile\t1\t1\t88\t22\t4.000\tCRC64\t0\ntotals\t1\t1\t88\t22\t4.000\tCRC64\t0\t1\n" "$4"
  exit 0
fi
printf "short"
exit 0
`)
	dir := t.TempDir()
	input := filepath.Join(dir, "in.xz")
	occupied := filepath.Join(dir, "out.txt")
	if err := os.WriteFile(input, []byte("archive"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(occupied, []byte("keep-me"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := Client{Manifest: testManifest}
	_, err := c.Decompress(t.Context(), provider.Call{Path: "xz decompress", JSON: true, Printer: testPrinter(t)}, DecompressRequest{
		Input: input, Output: occupied, Force: true,
	})
	var rt *RuntimeError
	if !errors.As(err, &rt) {
		t.Fatalf("expected RuntimeError on truncated exit-0 output, got %v", err)
	}
	got, readErr := os.ReadFile(occupied)
	if readErr != nil || string(got) != "keep-me" {
		t.Fatalf("occupied destination altered: %q (%v)", string(got), readErr)
	}
}

func TestCompressRoundTripAndMismatchKeepsOccupied(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "in.txt")
	occupied := filepath.Join(dir, "out.xz")
	if err := os.WriteFile(input, []byte("exact round-trip payload\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(occupied, []byte("keep-me"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := Client{Manifest: testManifest}

	t.Run("mismatch on round-trip leaves occupied file untouched", func(t *testing.T) {
		installFakeXZ(t, `
if [ "$1" = "--version" ]; then echo "xz (XZ Utils) 5.8.4"; exit 0; fi
if [ "$1" = "-d" ]; then printf "corrupted"; exit 0; fi
printf '\375\067\172\130\132\000payload'
exit 0
`)
		_, err := c.Compress(t.Context(), provider.Call{Path: "xz compress", JSON: true, Printer: testPrinter(t)}, CompressRequest{
			Input: input, Output: occupied, Level: 6, Force: true,
		})
		var rt *RuntimeError
		if !errors.As(err, &rt) {
			t.Fatalf("expected RuntimeError on round-trip mismatch, got %v", err)
		}
		got, readErr := os.ReadFile(occupied)
		if readErr != nil || string(got) != "keep-me" {
			t.Fatalf("occupied destination altered: %q (%v)", string(got), readErr)
		}
	})

	t.Run("matching round-trip publishes output", func(t *testing.T) {
		installFakeXZ(t, `
if [ "$1" = "--version" ]; then echo "xz (XZ Utils) 5.8.4"; exit 0; fi
if [ "$1" = "-d" ]; then tail -c +7 "$4"; exit 0; fi
printf '\375\067\172\130\132\000'
cat "$5"
exit 0
`)
		fresh := filepath.Join(dir, "fresh.xz")
		res, err := c.Compress(t.Context(), provider.Call{Path: "xz compress", JSON: true, Printer: testPrinter(t)}, CompressRequest{
			Input: input, Output: fresh, Level: 6,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.BytesWritten != int64(6+len("exact round-trip payload\n")) {
			t.Fatalf("unexpected BytesWritten: %d", res.BytesWritten)
		}
	})
}

func TestCancellationVerdicts(t *testing.T) {
	m, err := contract.ParseManifest(testManifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	printer := testPrinter(t)

	for _, tc := range []struct {
		name   string
		signal syscall.Signal
		want   contract.Verdict
	}{
		{"sigint", syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{"sigterm", syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			if err := os.Mkdir(bin, 0o700); err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(dir, "started")
			script := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo 'xz (XZ Utils) 5.8.4'; exit 0; fi\n: > \"" + marker + "\"\nexec /bin/sleep 10\n"
			if err := os.WriteFile(filepath.Join(bin, "xz"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			input := filepath.Join(dir, "input.txt")
			if err := os.WriteFile(input, []byte("payload\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			c := Client{Manifest: testManifest}
			providertest.Cancels(t, reg, providertest.CancelCase{
				Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{input},
			}, func(ctx context.Context) contract.Outcome {
				_, err := c.Compress(ctx, provider.Call{Path: "xz compress", JSON: true, Printer: printer}, CompressRequest{
					Input: input, Output: filepath.Join(dir, "out.xz"), Level: 6,
				})
				var wrapErr *WrapOutcomeError
				if errors.As(err, &wrapErr) {
					return wrapErr.Outcome
				}
				return contract.Outcome{Errors: []contract.Problem{{Code: contract.Runtime}}}
			})
		})
	}
}

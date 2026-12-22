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
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

var testManifest = []byte(`
format_version = 1
contract_version = 1
domain = "zstd"

[programs.zstd]
version = "1.6.0"
install = { brew = ["brew", "install", "zstd"], pacman = ["sudo", "pacman", "-S", "zstd"] }

[[commands]]
path = "zstd"
summary = "zstd.summary"

[[commands]]
path = "zstd compress"
summary = "zstd.command.compress"
effects = { user_writes = true, network = false, paid = false }
modes = { dry_run = true }
requires = { bins = ["zstd"] }

[[commands]]
path = "zstd decompress"
summary = "zstd.command.decompress"
effects = { user_writes = true, network = false, paid = false }
modes = { dry_run = true }
requires = { bins = ["zstd"] }
`)

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	bundle, err := i18n.Load(i18n.Locales())
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func installFakeZstd(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "zstd"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestParseVerboseListing(t *testing.T) {
	t.Run("known size with KiB display", func(t *testing.T) {
		raw := "/tmp/big.zst \n# Zstandard Frames: 1\nDictID: 0\nWindow Size: 66.4 KiB (68000 B)\nCompressed Size: 60 B (60 B)\nDecompressed Size: 66.4 KiB (68000 B)\nRatio: 1133.3333\nCheck: XXH64 e88bf398\n"
		got, err := ParseVerboseListing("/tmp/big.zst", []byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if got.Frames != 1 || got.CompressedBytes != 60 || got.UncompressedBytes != 68000 || !got.UncompressedSizeKnown {
			t.Fatalf("unexpected result: %+v", got)
		}
	})

	t.Run("streamed frame without decompressed size", func(t *testing.T) {
		raw := "/tmp/multi.zst \n# Zstandard Frames: 2\nDictID: 0\nCompressed Size: 44 B (44 B)\nCheck: XXH64\n"
		got, err := ParseVerboseListing("/tmp/multi.zst", []byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if got.Frames != 2 || got.CompressedBytes != 44 || got.UncompressedBytes != 0 || got.UncompressedSizeKnown {
			t.Fatalf("unexpected result: %+v", got)
		}
	})

	t.Run("newline-containing filename cannot spoof metadata", func(t *testing.T) {
		name := "/tmp/stream\n# Zstandard Frames: 99\nDecompressed Size: 9 B (9 B)\nfile.zst"
		raw := name + " \n# Zstandard Frames: 1\nDictID: 0\nWindow Size: 2.00 MiB (2097152 B)\nCompressed Size: 18 B (18 B)\nCheck: XXH64 889f6da3\n"
		got, err := ParseVerboseListing(name, []byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if got.Frames != 1 || got.CompressedBytes != 18 || got.UncompressedBytes != 0 || got.UncompressedSizeKnown {
			t.Fatalf("spoofed result: %+v", got)
		}
	})

	t.Run("malformed output rejected", func(t *testing.T) {
		if _, err := ParseVerboseListing("/tmp/bad.zst", []byte("garbage\n")); err == nil {
			t.Fatal("expected parse error")
		}
	})
}

func TestVerifyMagicPrefix(t *testing.T) {
	if err := verifyMagicPrefix(bytes.NewReader(append([]byte{}, zstdFrameMagic...)), zstdFrameMagic); err != nil {
		t.Fatalf("valid frame magic failed: %v", err)
	}
	if err := verifyMagicPrefix(bytes.NewReader([]byte{0x00, 0x01, 0x02, 0x03}), zstdFrameMagic); err == nil {
		t.Fatal("expected error for invalid magic")
	}
	if err := verifyMagicPrefix(bytes.NewReader([]byte{0x28, 0xb5}), zstdFrameMagic); err == nil {
		t.Fatal("expected error for truncated header")
	}
}

func TestParseTestByteCount(t *testing.T) {
	t.Run("streamed and newline filename", func(t *testing.T) {
		name := "/tmp/stream\nfake: 5 bytes\nfile.zst"
		raw := "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***\n" + name + ": 1000 bytes \n"
		got, err := ParseTestByteCount(name, []byte(raw))
		if err != nil || got != 1000 {
			t.Fatalf("got %d, %v; want 1000, nil", got, err)
		}
	})

	t.Run("padded short relative filename", func(t *testing.T) {
		raw := "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***\n./sample.txt.zst    : 24 bytes \n"
		got, err := ParseTestByteCount("sample.txt.zst", []byte(raw))
		if err != nil || got != 24 {
			t.Fatalf("got %d, %v; want 24, nil", got, err)
		}
	})

	t.Run("zero bytes", func(t *testing.T) {
		raw := "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***\n/tmp/empty.zst: 0 bytes \n"
		got, err := ParseTestByteCount("/tmp/empty.zst", []byte(raw))
		if err != nil || got != 0 {
			t.Fatalf("got %d, %v; want 0, nil", got, err)
		}
	})

	t.Run("malformed rejected", func(t *testing.T) {
		if _, err := ParseTestByteCount("/tmp/a.zst", []byte("unexpected\n")); err == nil {
			t.Fatal("expected parse error")
		}
	})
}

func TestDecompressTruncatedExitZeroKeepsOccupied(t *testing.T) {
	installFakeZstd(t, `
if [ "$1" = "--version" ]; then echo "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***"; exit 0; fi
if [ "$2" = "--test" ]; then
  printf "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***\n%s: 1000 bytes \n" "$4" >&2
  exit 0
fi
printf "short"
exit 0
`)
	dir := t.TempDir()
	input := filepath.Join(dir, "stream.zst")
	occupied := filepath.Join(dir, "out.txt")
	if err := os.WriteFile(input, []byte("archive"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(occupied, []byte("keep-me"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := Client{Manifest: testManifest}
	_, err := c.Decompress(t.Context(), provider.Call{Path: "zstd decompress", JSON: true, Printer: testPrinter(t)}, DecompressRequest{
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
	occupied := filepath.Join(dir, "out.zst")
	if err := os.WriteFile(input, []byte("exact round-trip payload\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(occupied, []byte("keep-me"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := Client{Manifest: testManifest}

	t.Run("mismatch on round-trip leaves occupied file untouched", func(t *testing.T) {
		installFakeZstd(t, `
if [ "$1" = "--version" ]; then echo "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***"; exit 0; fi
if [ "$2" = "-d" ]; then printf "corrupted"; exit 0; fi
printf '\050\265\057\375payload'
exit 0
`)
		_, err := c.Compress(t.Context(), provider.Call{Path: "zstd compress", JSON: true, Printer: testPrinter(t)}, CompressRequest{
			Input: input, Output: occupied, Level: 3, Force: true,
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
		installFakeZstd(t, `
if [ "$1" = "--version" ]; then echo "*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***"; exit 0; fi
if [ "$2" = "-d" ]; then tail -c +5 "$5"; exit 0; fi
printf '\050\265\057\375'
cat "$5"
exit 0
`)
		fresh := filepath.Join(dir, "fresh.zst")
		res, err := c.Compress(t.Context(), provider.Call{Path: "zstd compress", JSON: true, Printer: testPrinter(t)}, CompressRequest{
			Input: input, Output: fresh, Level: 3,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.BytesWritten != int64(4+len("exact round-trip payload\n")) {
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
			script := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo '*** Zstandard CLI (64-bit) v1.6.0, by Yann Collet ***'; exit 0; fi\n: > \"" + marker + "\"\nexec /bin/sleep 10\n"
			if err := os.WriteFile(filepath.Join(bin, "zstd"), []byte(script), 0o700); err != nil {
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
				_, err := c.Compress(ctx, provider.Call{Path: "zstd compress", JSON: true, Printer: printer}, CompressRequest{
					Input: input, Output: filepath.Join(dir, "out.zst"), Level: 3,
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
